package artwork

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// Fetcher fills in missing pictures in the background.
type Fetcher struct {
	Store          *store.Store
	Dir            string // <data>/images
	Sources        []Source
	Gate           egress.Gate       // which sources this account allows; without one no picture is downloaded
	ImageTransport http.RoundTripper // nil uses the shared public-only transport
	Log            *slog.Logger
	OnSaved        func()  // called after new pictures were stored (to drop cached pages)
	Library        Library // the user's own music library, asked first in the background; nil = none

	mu    sync.RWMutex // held while a restore replaces the database and pictures
	epoch atomic.Int64 // goes up with every restore: item ids from before it mean nothing any more

	rechecking atomic.Bool // one Recheck at a time
	kickOnce   sync.Once
	kick       chan struct{}
	own        lane // of the library
	offers     offerBox
	yearMisses map[int64]*yearMiss // per album; only used by yearRound, so by one goroutine
	wantMu     sync.Mutex
	wanted     map[string][]int64 // per kind, see Want
}

// Library is the user's own music library (Navidrome).
type Library interface {
	Connected() bool
	// Cover returns the cover of an album and the id the library gives it, or nothing when it does not have the album.
	Cover(ctx context.Context, m store.Missing) (raw []byte, id string, err error)
}

const maxWanted = 500

// Replacing keeps the fetcher from saving anything until the returned func is called (during a restore).
func (f *Fetcher) Replacing() func() {
	f.mu.Lock()
	return func() { f.epoch.Add(1); f.mu.Unlock() }
}

type epochKey struct{}

// pin remembers the current epoch in ctx; stale then reports whether a restore came in between. It also adds the account's gate.
func (f *Fetcher) pin(ctx context.Context) context.Context {
	if ctx.Value(epochKey{}) != nil {
		return ctx
	}
	return context.WithValue(f.gated(ctx), epochKey{}, f.epoch.Load())
}

func (f *Fetcher) gated(ctx context.Context) context.Context {
	if f.Gate == nil {
		return ctx
	}
	return egress.With(ctx, f.Gate)
}

// Searching reports whether any source is switched on, so whether looking for pictures makes sense.
func (f *Fetcher) Searching() bool {
	ctx := f.gated(context.Background())
	return slices.ContainsFunc(f.Sources, func(s Source) bool { return !egress.Off(ctx, s.ID()) })
}

func (f *Fetcher) stale(ctx context.Context) bool {
	e, ok := ctx.Value(epochKey{}).(int64)
	return ok && e != f.epoch.Load()
}

func (f *Fetcher) kicks() chan struct{} {
	f.kickOnce.Do(func() { f.kick = make(chan struct{}, 1) })
	return f.kick
}

// Kick makes Run look for missing pictures right now instead of at its next tick.
func (f *Fetcher) Kick() {
	select {
	case f.kicks() <- struct{}{}:
	default: // a kick is already waiting
	}
}

// Want puts items first in line, as someone looks at them now. Asking for the same ones again changes nothing.
func (f *Fetcher) Want(kind string, ids ...int64) {
	f.wantMu.Lock()
	fresh := slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return slices.Contains(f.wanted[kind], id) })
	if len(fresh) > 0 {
		all := append(fresh, f.wanted[kind]...)
		if f.wanted == nil {
			f.wanted = map[string][]int64{}
		}
		f.wanted[kind] = all[:min(len(all), maxWanted)]
	}
	f.wantMu.Unlock()
	if len(fresh) > 0 {
		f.Kick()
	}
}

func (f *Fetcher) wants(kind string) []int64 {
	f.wantMu.Lock()
	defer f.wantMu.Unlock()
	return slices.Clone(f.wanted[kind])
}

// kicked reports whether a kick is waiting: something new plays, and its picture goes before a long backlog.
func (f *Fetcher) kicked() bool { return len(f.kicks()) > 0 }

// rulesVersion goes up whenever the matching rules change, so earlier misses are tried again once.
const rulesVersion = 6

// Signature describes the active sources and rules; it changes when a retry of all misses makes sense.
func (f *Fetcher) Signature() string {
	ids := make([]string, len(f.Sources))
	for i, s := range f.Sources {
		ids[i] = s.ID()
	}
	return fmt.Sprintf("v%d:%s", rulesVersion, strings.Join(ids, ","))
}

// Run checks for missing pictures every interval until stop is closed.
func (f *Fetcher) Run(stop <-chan struct{}, interval time.Duration) {
	if len(f.Sources) == 0 && f.Library == nil {
		return
	}
	ids := make([]string, len(f.Sources))
	for i, src := range f.Sources {
		ids[i] = src.ID()
	}
	if f.Searching() {
		f.Log.Info("fetching pictures enabled", "sources", ids)
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	ctx, cancel := context.WithCancel(context.Background()) // stop also aborts a running round
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	if n := f.RepairBroken(); n > 0 {
		f.Log.Info("refetching pictures whose file is missing", "count", n)
	}
	for {
		for more := true; more && ctx.Err() == nil; { // more to do: continue right away, do not wait a minute
			select { // this round handles the kick; one that comes in later ends the round early
			case <-f.kicks():
			default:
			}
			more, _ = f.round(ctx, 50)
		}
		if ctx.Err() == nil && !f.kicked() { // then release years, one after the other: together they would query MusicBrainz too often
			if full, _ := f.yearRound(ctx, 50); full {
				continue // pictures that may be tried again by now go in between
			}
		}
		select {
		case <-stop:
			return
		case <-t.C:
		case <-f.kicks():
		}
	}
}

// RepairBroken clears pictures that are referenced but whose files are missing (e.g. never copied from Koito),
// so they are fetched again. Returns how many references were cleared.
func (f *Fetcher) RepairBroken() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	n := 0
	for _, kind := range []string{"album", "artist"} {
		refs, err := f.Store.ImageRefs(kind)
		if err != nil {
			f.Log.Error("checking pictures failed", "err", err)
			continue
		}
		for id, img := range refs {
			if len(img) < 3 || filepath.Base(img) != img {
				continue
			}
			if files, err := os.ReadDir(filepath.Join(f.Dir, img[:2], img)); err == nil && len(files) > 0 {
				continue
			}
			if f.Store.ClearImage(kind, id) == nil {
				n++
			}
		}
	}
	if n > 0 && f.OnSaved != nil {
		f.OnSaved()
	}
	return n
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// itemGap is the rest between two items, on top of the gaps per service.
var itemGap = 250 * time.Millisecond

// round looks for up to limit albums and as many artists. full: there is probably more to do right away.
func (f *Fetcher) round(ctx context.Context, limit int) (full bool, saved int) {
	ctx = f.pin(ctx)
	unseen := 0 // saved, but the pages do not know yet
	show := func() {
		if unseen > 0 && f.OnSaved != nil {
			f.OnSaved()
		}
		unseen = 0
	}
	defer show()
	type batch struct {
		kind string
		only []int64
	}
	batches := []batch{{"album", nil}, {"artist", nil}}
	for _, kind := range []string{"artist", "album"} {
		if ids := f.wants(kind); len(ids) > 0 {
			batches = slices.Insert(batches, 0, batch{kind, ids})
		}
	}
	for _, b := range batches {
		kind := b.kind
		if !f.Searching() && !f.hasLibrary(kind) {
			continue // nobody to ask, or everything is switched off: a miss now says nothing, so do not record one
		}
		items, err := f.Store.MissingImages(kind, limit, b.only...)
		if err != nil {
			f.Log.Error("listing missing pictures failed", "err", err)
			continue
		}
		found, errStreak := 0, 0 // errors in a row that had nothing to do with a paused source
		for i, m := range items {
			if ctx.Err() != nil {
				return false, saved
			}
			if i > 0 && f.kicked() { // the newest items come first, so a new round starts with what plays now
				return true, saved
			}
			ok, miss := f.one(ctx, kind, m, true)
			if f.stale(ctx) || (!ok && ctx.Err() != nil) { // restore or shutdown: do not record a failed attempt
				return false, saved
			}
			if !ok && !f.same(kind, m) { // removed or renamed meanwhile: this miss says nothing about what has the id now
				continue
			}
			switch {
			case ok:
				saved++
				found++
				unseen++
				if i == 0 { // the newest one shows right away, the rest together so pages don't reload for every picture
					show()
				}
				errStreak = 0
			case miss.failed: // e.g. the network
				errStreak++
			default:
				errStreak = 0
			}
			if !ok {
				f.Store.MarkTried(kind, m.ID, miss.retry)
				if miss.retry.IsZero() {
					f.Log.Info("no picture found", "kind", kind, "name", m.Name, "artist", m.Artist)
				}
			}
			if errStreak >= 5 {
				f.Log.Warn("sources return errors, stopping this round", "kind", kind)
				break // the other kind still gets its turn
			}
			if !sleepCtx(ctx, itemGap) { // be kind to the sources
				return false, saved
			}
		}
		if len(items) > 0 {
			f.Log.Info("picture round done", "kind", kind, "tried", len(items), "found", found)
		}
		if len(items) >= limit && errStreak < 5 {
			full = true
		}
		show()
	}
	return full, saved
}

// outcome tells why no picture was found; without a retry every source answered and had nothing.
type outcome struct {
	retry  time.Time // when it makes sense to ask again
	failed bool      // a source failed on an error, as opposed to being paused
}

func (a outcome) and(b outcome) outcome {
	if b.retry.After(a.retry) {
		a.retry = b.retry
	}
	a.failed = a.failed || b.failed
	return a
}

// why turns an error of a source into an outcome. This is the one place that decides when an item is tried again.
// An item waits at least an hour, also after a short pause: a new try asks all other sources again too.
func (f *Fetcher) why(err error, source, kind, name string) outcome {
	soon := time.Now().Add(time.Hour)
	var l *later
	switch {
	case err == nil || err == errNone:
		return outcome{}
	case errors.As(err, &l):
		if l.cause != nil {
			f.Log.Warn("source is too busy or keeps failing, pausing it", "source", source, "until", l.until, "err", l.cause)
		}
		if l.until.After(soon) {
			soon = l.until
		}
		return outcome{retry: soon}
	}
	f.Log.Warn("picture lookup failed", "source", source, "kind", kind, "name", name, "err", err)
	return outcome{retry: soon, failed: true}
}

func (f *Fetcher) hasLibrary(kind string) bool {
	return kind == "album" && f.Library != nil && f.Library.Connected()
}

// question is one way to look for the picture of an item. No picture and no error means: not there.
type question struct {
	source string
	ask    func(context.Context) ([]byte, error)
	saved  func() // called when its picture is in use; may be nil
}

// questions lists all ways to look for a picture, in order: the user's own library, then every source by name,
// and for an album every source by song.
func (f *Fetcher) questions(kind string, m store.Missing, library bool) (out []question) {
	if library && f.hasLibrary(kind) {
		id := ""
		out = append(out, question{"library", func(ctx context.Context) (raw []byte, err error) {
			if err = f.own.paused(); err == nil {
				raw, id, err = f.Library.Cover(ctx, m)
				err = f.own.result(err)
			}
			return raw, err
		}, func() { f.Store.SetSetting(store.NavidromeCoverKey(m.ID), id) }})
	}
	online := func(src Source, find func(context.Context) (string, error)) {
		out = append(out, question{src.ID(), func(ctx context.Context) ([]byte, error) {
			if egress.Off(ctx, src.ID()) {
				return nil, nil
			}
			ctx = egress.To(ctx, src.ID())
			u, err := find(ctx)
			if err != nil || u == "" {
				return nil, err
			}
			return f.download(ctx, u)
		}, nil})
	}
	names := []store.Missing{m}
	if first := textnorm.FirstJoinedArtist(m.Name); kind == "artist" && first != "" { // "A, B": the picture of the first name will do
		names = append(names, store.Missing{Name: first, MBID: m.MBID})
	}
	for _, n := range names {
		for _, src := range f.Sources {
			online(src, func(ctx context.Context) (string, error) { return src.Find(ctx, kind, n) })
		}
	}
	for _, src := range f.Sources {
		if s, ok := src.(songSource); ok && kind == "album" {
			online(src, func(ctx context.Context) (string, error) { return s.FindBySong(ctx, m) })
		}
	}
	return out
}

// one looks for the picture of an item, saves the first one found, and otherwise tells why there is none.
func (f *Fetcher) one(ctx context.Context, kind string, m store.Missing, library bool) (bool, outcome) {
	var miss outcome
	for _, q := range f.questions(kind, m, library) {
		raw, err := q.ask(ctx)
		if ctx.Err() != nil {
			return false, miss
		}
		if err != nil {
			miss = miss.and(f.why(err, q.source, kind, m.Name))
			continue
		}
		if raw == nil {
			continue
		}
		if done, ok, err := f.link(ctx, q, kind, m, raw); done {
			return ok, f.why(err, q.source, kind, m.Name)
		}
	}
	return false, miss
}

// same reports whether the id still belongs to the item that was looked up (ids are used again).
func (f *Fetcher) same(kind string, m store.Missing) bool {
	now, err := f.Store.MissingFor(kind, m.ID)
	return err == nil && now.Name == m.Name && now.Artist == m.Artist
}

// Lookup searches a picture for something that is not in the library, and returns its id. It is "" when no source has one.
func (f *Fetcher) Lookup(ctx context.Context, kind, artist, album string) (string, error) {
	ctx = f.pin(ctx)
	m := store.Missing{Name: artist}
	if kind == "album" {
		m = store.Missing{Name: album, Artist: artist}
	}
	var miss outcome
	for _, q := range f.questions(kind, m, false) {
		raw, err := q.ask(ctx)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			miss = miss.and(f.why(err, q.source, kind, m.Name))
			continue
		}
		if raw == nil {
			continue
		}
		if id, err := f.keep(ctx, raw); err == nil {
			return id, nil
		}
	}
	if !miss.retry.IsZero() {
		return "", errNotAnswered
	}
	return "", nil
}

var errNotAnswered = errors.New("not every source answered")

func (f *Fetcher) keep(ctx context.Context, raw []byte) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.stale(ctx) {
		return "", errNotAnswered
	}
	return f.save(raw)
}

// link saves a downloaded picture and gives it to the item. done is false when another source may still do better.
func (f *Fetcher) link(ctx context.Context, q question, kind string, m store.Missing, raw []byte) (done, ok bool, err error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.stale(ctx) {
		return true, false, nil
	}
	id, err := f.save(raw)
	if err != nil {
		f.Log.Warn("processing picture failed", "source", q.source, "name", m.Name, "err", err)
		return false, false, nil
	}
	set, err := f.Store.SetFoundImage(kind, m, id)
	if !set {
		_ = os.RemoveAll(filepath.Join(f.Dir, id[:2], id))
		if err != nil {
			f.Log.Error("linking picture failed", "err", err)
		} // else it got another picture meanwhile, or is gone
		return true, false, err
	}
	if q.saved != nil {
		q.saved()
	}
	if m.Image != "" {
		f.Store.DeleteUnreferencedImage(f.Dir, m.Image)
	}
	f.Log.Info("picture saved", "source", q.source, "kind", kind, "name", m.Name)
	return true, true, nil
}

// specialNets are not public, but the checks of package net let them through.
var specialNets = func() (out []*net.IPNet) {
	for _, c := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16"} {
		_, n, err := net.ParseCIDR(c)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}()

// IsPublicIP reports whether ip is globally routable (blocking loopback, RFC1918, link-local, CGNAT, multicast).
func IsPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, n := range specialNets {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}

func validatePublicURL(p *url.URL) error {
	if p == nil || (p.Scheme != "http" && p.Scheme != "https") || p.Hostname() == "" || p.Opaque != "" {
		return errors.New("that is not a valid link (start with http:// or https://)")
	}
	if p.User != nil {
		return fmt.Errorf("username or password in the URL is not allowed")
	}
	host := strings.TrimRight(strings.ToLower(p.Hostname()), ".")
	if host == "" || strings.Contains(host, "%") {
		return errors.New("invalid image host")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("local host names are not allowed")
	}
	if ip := net.ParseIP(host); ip != nil && !IsPublicIP(ip) {
		return fmt.Errorf("private or local IP addresses are not allowed")
	}
	return nil
}

// Resolve once per new connection. Only numeric destinations from the checked
// answer set are dialled. HTTP Host, TLS verification and pooling use the original name.
type imageDialer struct {
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
}

func (d imageDialer) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ips, err := d.lookup(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("image host has no addresses")
	}
	for _, ip := range ips {
		if ip.Zone() != "" || !IsPublicIP(net.IP(ip.AsSlice())) {
			return nil, errors.New("image host must resolve only to public addresses")
		}
	}
	for i, ip := range ips {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Leave time for the next address on dual-stack networks.
		deadline, _ := ctx.Deadline()
		attempt, stop := context.WithTimeout(ctx, time.Until(deadline)/time.Duration(len(ips)-i))
		var conn net.Conn
		conn, err = d.dial(attempt, network, net.JoinHostPort(ip.Unmap().String(), port))
		stop()
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

var publicImageTransport = &http.Transport{
	DialContext:           imageDialer{lookup: net.DefaultResolver.LookupNetIP, dial: (&net.Dialer{}).DialContext}.dialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          10,
	IdleConnTimeout:       30 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 10 * time.Second,
}

// Both provider results and pasted links follow this policy. Navidrome uses
// its authenticated client and supplies image bytes separately.
func (f *Fetcher) download(ctx context.Context, raw string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errors.New("invalid image link")
	}
	if err := validatePublicURL(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	next := http.RoundTripper(publicImageTransport)
	if f.ImageTransport != nil {
		next = f.ImageTransport
	}
	hc := http.Client{Timeout: 15 * time.Second, Transport: egress.Transport{Next: next},
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return validatePublicURL(next.URL)
		}}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNone
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDownload))
}

// SaveBytes crops, resizes and writes thumbnails to <baseDir>/<id[:2]>/<id>/<N>x<N>.jpg and returns the id.
func SaveBytes(baseDir string, raw []byte) (string, error) {
	thumbs, err := Thumbnails(raw)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	dir := filepath.Join(baseDir, id[:2], id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for n, b := range thumbs {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%dx%d.jpg", n, n)), b, 0o644); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	return id, nil
}

// save writes the thumbnails to <dir>/<id[:2]>/<id>/<N>x<N>.jpg and returns the id.
func (f *Fetcher) save(raw []byte) (string, error) { return SaveBytes(f.Dir, raw) }

// FromBytes stores a picture someone uploaded and returns its id.
func (f *Fetcher) FromBytes(raw []byte) (string, error) { return f.save(raw) }

// FromURL downloads a picture from a public link someone pasted (http/https only) and returns its id.
func (f *Fetcher) FromURL(ctx context.Context, u string) (string, error) {
	raw, err := f.download(egress.To(f.gated(ctx), "link"), u)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	return f.save(raw)
}

// Refresh looks the item up again at all sources; the old picture stays when nothing is found.
func (f *Fetcher) Refresh(ctx context.Context, kind string, id int64) (bool, error) {
	ctx = f.pin(ctx)
	m, err := f.Store.MissingFor(kind, id)
	if err != nil {
		return false, err
	}
	m.Image = f.Store.Image(kind, id)
	ok, _ := f.one(ctx, kind, m, false) // asked for online, so not the library
	return ok, nil
}

// Rechecking reports whether a Recheck is running.
func (f *Fetcher) Rechecking() bool { return f.rechecking.Load() }

// Recheck searches the suspect albums again (now with an artist check); a picture stays when nothing matches.
// It runs one at a time and is gentle on the sources. Returns how many albums were checked and how many got a new picture.
func (f *Fetcher) Recheck(ctx context.Context) (checked, replaced int) {
	if !f.rechecking.CompareAndSwap(false, true) {
		return 0, 0
	}
	defer f.rechecking.Store(false)
	ctx = f.pin(ctx)
	ids, err := f.Store.SuspectAlbums()
	if err != nil {
		f.Log.Error("checking covers failed", "err", err)
		return 0, 0
	}
	for _, id := range ids {
		if ctx.Err() != nil || f.stale(ctx) {
			break
		}
		if f.Store.Setting(store.NavidromeCoverKey(id), "") != "" {
			continue // the cover came from the user's own Navidrome: never swap it for one found online
		}
		checked++
		if ok, _ := f.Refresh(ctx, "album", id); ok {
			replaced++
		}
		if !sleepCtx(ctx, itemGap) { // friendly to the sources, like the normal rounds
			break
		}
	}
	if replaced > 0 && f.OnSaved != nil {
		f.OnSaved()
	}
	f.Log.Info("covers checked", "checked", checked, "replaced", replaced)
	return checked, replaced
}
