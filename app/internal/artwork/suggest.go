package artwork

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// This file offers pictures for someone to choose from. It asks the same sources with looser questions, so it also returns
// doubtful ones; the automatic search never uses these and keeps its strict rules (match.go).

const (
	maxOffered = 8
	maxLooked  = 16 // previews that are downloaded to end up with maxOffered different ones
	keptOffers = 400
)

// askTime is how long the sources get. Once one of them has found the item, the others get only moreTime, and twice
// that when it only found something doubtful: a slow service must not hold up what is already there.
var askTime, moreTime = 8 * time.Second, 1500 * time.Millisecond

// ErrGone: an offer from before a restart or restore, or one that made room for newer ones.
var ErrGone = errors.New("this suggestion has expired")

// Offer is a picture to choose from. Its address stays on the server: the browser only gets the ID.
type Offer struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Source string `json:"source"`
	Sure   bool   `json:"sure"` // both title and artist are right

	kind    string
	item    int64
	epoch   int64
	full    string // address of the picture itself
	raw     []byte // the picture itself, from the user's own library
	preview []byte
}

// candidate is what a source finds; px is the size of the full picture.
type candidate struct {
	title, artist string
	full, small   string
	raw           []byte
	px            int
	source        string
	rank          int
}

// suggester is a Source that can also return results that only look like the item.
type suggester interface {
	Suggest(ctx context.Context, kind string, m store.Missing) ([]candidate, error)
}

// rank says how well a result fits, lower is better; -1 has nothing to do with it.
func rank(kind string, m store.Missing, title, artist string) int {
	want, got := plain(bare(m.Name)), plain(bare(title))
	alike := want != "" && got != "" && (strings.Contains(want, got) || strings.Contains(got, want))
	if kind == "artist" {
		switch {
		case same(m.Name, title):
			return 0
		case alike:
			return 1
		}
		return 2
	}
	ours := m.Artist != "" && artist != "" && artistOK(m.Artist, artist)
	switch {
	case ours && sameAlbum(m.Name, title, m.Artist):
		return 0
	case ours && alike:
		return 1
	case same(m.Name, title):
		return 2
	case ours: // another album of this artist: a song may be on it
		return 3
	}
	return -1
}

// Suggestions is what Suggest found.
type Suggestions struct {
	Offers  []Offer
	Partly  bool   // not every source answered
	Library string // what the user's own library said: "found", "none", "failed", or "" when it was not asked
}

// Suggest returns up to maxOffered different pictures, the best first.
func (f *Fetcher) Suggest(ctx context.Context, kind string, id int64) (out Suggestions, err error) {
	ctx = f.pin(ctx)
	m, err := f.Store.MissingFor(kind, id)
	if err != nil {
		return out, err
	}
	found, partly, library := f.candidates(ctx, kind, m)
	out.Partly, out.Library = partly, library
	epoch := f.epoch.Load()
	for _, c := range f.previews(ctx, found) {
		if c.source == "navidrome" {
			out.Library = "found"
		}
		out.Offers = append(out.Offers, Offer{ID: uuid.NewString(), Title: c.title, Artist: c.artist, Source: c.source, Sure: c.rank == 0,
			kind: kind, item: id, epoch: epoch, full: c.full, raw: c.raw, preview: c.preview})
	}
	f.offers.add(out.Offers)
	return out, ctx.Err()
}

// candidates asks all sources at the same time.
func (f *Fetcher) candidates(ctx context.Context, kind string, m store.Missing) (out []candidate, partly bool, library string) {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	type asked struct {
		source string
		ask    func(context.Context) ([]candidate, error)
	}
	var all []asked
	if f.hasLibrary(kind) {
		library = "none"
		all = append(all, asked{"navidrome", func(ctx context.Context) ([]candidate, error) {
			raw, _, err := f.Library.Cover(ctx, m)
			if err != nil || raw == nil {
				return nil, err
			}
			return []candidate{{title: m.Name, artist: m.Artist, raw: raw, px: 640}}, nil
		}})
	}
	for _, src := range f.Sources {
		if s, ok := src.(suggester); ok && !egress.Off(ctx, src.ID()) {
			all = append(all, asked{src.ID(), func(ctx context.Context) ([]candidate, error) {
				ctx = egress.To(ctx, src.ID())
				got, err := s.Suggest(ctx, kind, m)
				if first := textnorm.FirstJoinedArtist(m.Name); err == nil && kind == "artist" && first != "" {
					var more []candidate
					more, err = s.Suggest(ctx, kind, store.Missing{Name: first})
					got = append(got, more...)
				}
				return got, err
			}})
		}
	}
	found := make([][]candidate, len(all))
	errs := make([]error, len(all))
	var wg sync.WaitGroup
	for i, a := range all {
		wg.Go(func() {
			found[i], errs[i] = a.ask(ctx)
			if slices.ContainsFunc(found[i], func(c candidate) bool { return rank(kind, m, c.title, c.artist) == 0 }) {
				time.AfterFunc(moreTime, cancel)
			} else if len(found[i]) > 0 {
				time.AfterFunc(2*moreTime, cancel)
			}
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil && err != errNone {
			partly = true
			if all[i].source == "navidrome" {
				library = "failed"
			}
			if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
				f.why(err, all[i].source, kind, m.Name)
			}
		}
	}
	seen := map[string]bool{}
	for n, more := 0, true; more; n++ { // the first of every source, then the second of every source, and so on
		more = false
		for i, list := range found {
			if n >= len(list) {
				continue
			}
			more = true
			c := list[n]
			c.source, c.rank = all[i].source, rank(kind, m, c.title, c.artist)
			if c.source == "navidrome" { // matched already, and what people have themselves goes first
				c.rank = 0
			}
			if c.rank < 0 || c.raw == nil && (c.full == "" || seen[c.full]) {
				continue
			}
			seen[c.full] = true
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b candidate) int { return a.rank - b.rank })
	if kind == "artist" && len(out) > 0 && out[0].rank < 2 { // other names only help when nothing looks like it, such as after a typing error
		out = slices.DeleteFunc(out, func(c candidate) bool { return c.rank == 2 })
	}
	return out, partly, library
}

type seenCandidate struct {
	candidate
	preview []byte
	tiny    *image.RGBA
}

// previews downloads small versions and drops what does not load and what looks the same as a better one.
func (f *Fetcher) previews(ctx context.Context, found []candidate) (out []seenCandidate) {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	found = found[:min(len(found), maxLooked)]
	got := make([]*seenCandidate, len(found))
	slots := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, c := range found {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			raw, err := c.raw, error(nil)
			if raw == nil {
				raw, err = f.download(egress.To(ctx, c.source), c.small)
			}
			if err != nil {
				return
			}
			sq, err := decode(raw)
			if err != nil {
				return
			}
			rgba := sq.(*image.RGBA)
			side, largest := rgba.Bounds().Dx(), Sizes[len(Sizes)-1]
			if c.raw != nil && side > largest { // it waits in memory until someone picks it: no larger than what is stored
				var fit bytes.Buffer
				if jpeg.Encode(&fit, scale(rgba, largest), &jpeg.Options{Quality: 95}) == nil {
					c.raw = fit.Bytes()
				}
			}
			var buf bytes.Buffer
			if jpeg.Encode(&buf, scale(rgba, min(side, 300)), &jpeg.Options{Quality: 82}) == nil {
				got[i] = &seenCandidate{c, buf.Bytes(), scale(rgba, 8)}
			}
		})
	}
	wg.Wait()
next:
	for _, c := range got {
		if c == nil {
			continue
		}
		for i := range out {
			if looksLike(out[i].tiny, c.tiny) {
				if o := &out[i]; o.raw == nil && c.raw == nil && c.px > o.px { // the same picture, but larger
					o.full, o.px, o.source = c.full, c.px, c.source
				}
				continue next
			}
		}
		out = append(out, *c)
	}
	return out[:min(len(out), maxOffered)]
}

// looksLike compares two pictures of 8×8 pixels: the same cover from two services differs a little in colour and sharpness.
func looksLike(a, b *image.RGBA) bool {
	diff := 0
	for i := range a.Pix {
		diff += max(int(a.Pix[i]), int(b.Pix[i])) - min(int(a.Pix[i]), int(b.Pix[i]))
	}
	return diff < 8*8*3*9
}

// Preview returns the small JPEG of an offer.
func (f *Fetcher) Preview(id string) ([]byte, bool) {
	o, ok := f.offers.get(id)
	return o.preview, ok && o.epoch == f.epoch.Load()
}

// Accept downloads the picture of an offer for this item, stores it and returns its id.
func (f *Fetcher) Accept(ctx context.Context, kind string, item int64, id string) (string, error) {
	o, ok := f.offers.get(id)
	if !ok || o.kind != kind || o.item != item || o.epoch != f.epoch.Load() {
		return "", ErrGone
	}
	if o.raw != nil {
		return f.save(o.raw)
	}
	raw, err := f.download(egress.To(f.gated(ctx), o.Source), o.full)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}
	return f.save(raw)
}

// offerBox remembers the latest offers, in memory only.
type offerBox struct {
	mu    sync.Mutex
	byID  map[string]Offer
	order []string
}

func (b *offerBox) add(offers []Offer) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.byID == nil {
		b.byID = map[string]Offer{}
	}
	for _, o := range offers {
		b.byID[o.ID] = o
		b.order = append(b.order, o.ID)
	}
	for len(b.order) > keptOffers {
		delete(b.byID, b.order[0])
		b.order = b.order[1:]
	}
}

func (b *offerBox) get(id string) (Offer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	o, ok := b.byID[id]
	return o, ok
}

// What each source finds with a loose question.

func (d *deezer) Suggest(ctx context.Context, kind string, m store.Missing) (out []candidate, err error) {
	if kind == "artist" {
		hits, err := d.search(ctx, "artist", m.Name)
		for _, h := range hits {
			if same(m.Name, h.Name) { // only this one is likely to be chosen, and each check is a question more
				if u, err := d.photo(ctx, h); err == nil && u == "" {
					continue
				}
			}
			out = append(out, candidate{title: h.Name, full: dzPic(h.PictureXL), small: h.PictureMedium, px: 1000})
		}
		return out, err
	}
	albums := func(q string) error {
		hits, err := d.search(ctx, "album", q)
		for _, h := range hits {
			out = append(out, candidate{title: h.Title, artist: h.Artist.Name, full: dzPic(h.CoverXL), small: h.CoverMedium, px: 1000})
		}
		return err
	}
	if err = albums(strings.TrimSpace(m.Artist + " " + bare(m.Name))); err != nil {
		return out, err
	}
	songs, err := d.search(ctx, "track", strings.TrimSpace(m.Artist+" "+bare(m.Name)))
	for _, h := range songs { // the album such a song is on, which may be a compilation
		title := h.Album.Title
		if same(m.Name, h.Title) {
			title = h.Title
		}
		out = append(out, candidate{title: title, artist: h.Artist.Name, full: dzPic(h.Album.CoverXL), small: h.Album.CoverMedium, px: 1000})
	}
	if err == nil && len(out) < maxOffered && m.Artist != "" {
		err = albums(bare(m.Name))
	}
	return out, err
}

func (c *caa) Suggest(ctx context.Context, kind string, m store.Missing) (out []candidate, err error) {
	if kind != "album" {
		return nil, nil
	}
	add := func(what, id, title, artist string) {
		u := c.ep.CAA + "/" + what + "/" + url.PathEscape(id) + "/front-"
		out = append(out, candidate{title: title, artist: artist, full: u + "500", small: u + "250", px: 500})
	}
	if m.MBID != "" {
		add("release", m.MBID, m.Name, m.Artist)
	}
	if !c.mayMB(ctx) {
		return out, nil
	}
	ask := []string{fmt.Sprintf(`releasegroup:"%s"`, lucene(bare(m.Name)))}
	if m.Artist != "" {
		ask = []string{ask[0] + fmt.Sprintf(` AND artist:"%s"`, lucene(m.Artist)), ask[0]}
	}
	for _, q := range ask {
		groups, err := c.groups(ctx, q)
		if err != nil {
			return out, err
		}
		for _, g := range groups {
			add("release-group", g.ID, g.Title, g.Credit.String())
		}
		if len(groups) > 0 {
			break
		}
	}
	return out, nil
}

func (sp *spotify) Suggest(ctx context.Context, kind string, m store.Missing) (out []candidate, err error) {
	q := m.Name
	if kind == "album" {
		q = strings.TrimSpace(m.Artist + " " + bare(m.Name))
	}
	artists, albums, err := sp.search(ctx, kind, q, 10)
	items := albums
	if kind == "artist" {
		items = artists
	}
	for _, it := range items {
		if n := len(it.Images); n > 0 { // the largest first
			c := candidate{title: it.Name, full: it.Images[0].URL, small: it.Images[min(1, n-1)].URL, px: 640}
			if kind == "album" {
				c.artist = it.artist()
			}
			out = append(out, c)
		}
	}
	return out, err
}

func (i *itunes) Suggest(ctx context.Context, kind string, m store.Missing) (out []candidate, err error) {
	if kind != "album" {
		return nil, nil
	}
	small := func(h itHit) string { return strings.Replace(h.Art, "100x100bb", "300x300bb", 1) }
	term := strings.TrimSpace(m.Artist + " " + bare(m.Name))
	albums, err := i.search(ctx, "album", 10, term)
	for _, h := range albums {
		out = append(out, candidate{title: h.Collection, artist: h.Artist, full: h.cover(), small: small(h), px: 1000})
	}
	if err != nil || slices.ContainsFunc(albums, func(h itHit) bool { return rank(kind, m, h.Collection, h.Artist) == 0 }) {
		return out, err
	}
	songs, err := i.search(ctx, "song", 15, term)
	for _, h := range songs {
		title := h.Collection
		if same(m.Name, h.Track) {
			title = h.Track
		}
		out = append(out, candidate{title: title, artist: h.Artist, full: h.cover(), small: small(h), px: 1000})
	}
	return out, err
}
