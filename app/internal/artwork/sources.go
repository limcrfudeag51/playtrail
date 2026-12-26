// Package artwork fetches pictures for artists and albums from pluggable sources.
// To add a source: implement Source and add it to Sources().
package artwork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

const maxDownload = 12 << 20

// Source returns the URL of a picture for an item, or "" when it has none.
type Source interface {
	ID() string
	Find(ctx context.Context, kind string, m store.Missing) (string, error)
}

// Endpoints can be overridden in tests.
type Endpoints struct {
	Deezer, MusicBrainz, CAA, SpotifyAPI, SpotifyAuth, ITunes string
	SpotifyID, SpotifySecret                                  string // both empty = Spotify off
}

func DefaultEndpoints() Endpoints {
	return Endpoints{Deezer: "https://api.deezer.com", MusicBrainz: "https://musicbrainz.org/ws/2", CAA: "https://coverartarchive.org",
		SpotifyAPI: "https://api.spotify.com/v1", SpotifyAuth: "https://accounts.spotify.com/api/token", ITunes: "https://itunes.apple.com"}
}

// Sources builds the enabled sources in lookup order (Spotify first if there are keys, then caa, deezer).
func Sources(enabled map[string]bool, ep Endpoints, hc *http.Client) []Source {
	var out []Source
	if ep.SpotifyID != "" && ep.SpotifySecret != "" {
		out = append(out, &spotify{ep: ep, hc: hc})
	}
	if enabled["caa"] {
		out = append(out, &caa{ep: ep, hc: hc, mbs: enabled["musicbrainz"]})
	}
	if enabled["deezer"] {
		out = append(out, &deezer{ep.Deezer, hc})
	}
	if enabled["itunes"] {
		out = append(out, &itunes{base: ep.ITunes, hc: hc})
	}
	return out
}

func getJSON(ctx context.Context, hc *http.Client, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("%s: status %d", u, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

type deezer struct {
	base string
	hc   *http.Client
}

func (d *deezer) ID() string { return "deezer" }

func (d *deezer) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	var seen []string
	qs := []string{m.Name}
	path := "/search/artist"
	if kind == "album" {
		path = "/search/album"
		// search strictly first, then loosely (titles with ":" or "(" break the strict query)
		qs = []string{fmt.Sprintf(`artist:"%s" album:"%s"`, m.Artist, m.Name), m.Artist + " " + m.Name}
	}
	for _, q := range qs {
		var r struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			Data []struct {
				Name      string                `json:"name"`
				Title     string                `json:"title"`
				Artist    struct{ Name string } `json:"artist"`
				PictureXL string                `json:"picture_xl"`
				CoverXL   string                `json:"cover_xl"`
			} `json:"data"`
		}
		if err := getJSON(ctx, d.hc, d.base+path+"?limit=5&q="+url.QueryEscape(q), &r); err != nil {
			return "", err
		}
		if r.Error != nil { // Deezer reports errors (e.g. too many requests) with status 200
			return "", fmt.Errorf("deezer: %s", r.Error.Message)
		}
		for _, h := range r.Data {
			seen = append(seen, h.Name+h.Title)
		}
		// Only a match with the same name counts, otherwise you get random pictures.
		for _, hit := range r.Data {
			if kind == "artist" && same(m.Name, hit.Name) {
				return hit.PictureXL, nil
			}
			if kind == "album" && same(m.Name, hit.Title) && artistOK(m.Artist, hit.Artist.Name) {
				return hit.CoverXL, nil
			}
		}
	}
	return "", &noMatch{seen}
}

// noMatch is not a failure: the source answered, but nothing matched the name.
type noMatch struct{ got []string }

func (n *noMatch) Error() string { return fmt.Sprintf("no match, source returned: %q", n.got) }

var (
	// Only harmless additions; "(Remix)" or "(Live)" is a different album and stays.
	noise = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*(deluxe|edition|remaster|version|expanded|bonus)[^)\]]*[)\]]|\s+-\s+(single|ep)$`)
	punct = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

var prefix = regexp.MustCompile(`^(the|dj)\s+`)

// same compares names ignoring case, accents, punctuation, a leading "The"/"DJ",
// "(Deluxe Edition)" and " - Single/EP".
func same(a, b string) bool {
	n := func(x string) string {
		x = textnorm.FoldAccents(store.Key(x))
		x = prefix.ReplaceAllString(noise.ReplaceAllString(x, ""), "")
		return punct.ReplaceAllString(x, "")
	}
	return n(a) != "" && n(a) == n(b)
}

// artistOK: an album hit only counts when its artist matches (or contains) the wanted one, so a different
// artist's album with the same title is not used. Unknown wanted/found artist = no objection.
func artistOK(want, got string) bool {
	w, g := store.Key(want), store.Key(got)
	return w == "" || g == "" || strings.Contains(g, w) || strings.Contains(w, g)
}

type caa struct {
	ep  Endpoints
	hc  *http.Client
	mbs bool // whether MusicBrainz may be searched when the mbid is missing
	// MusicBrainz sometimes blocks (503); then stop searching for a while (mbPause) instead of getting a 503 on every request.
	mbMu    sync.Mutex
	mbPause time.Time
	mbGate  gate
}

func (c *caa) ID() string { return "caa" }

// Find only handles albums: the Cover Art Archive has no artist pictures.
func (c *caa) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if kind != "album" {
		return "", nil
	}
	if m.MBID != "" {
		return c.ep.CAA + "/release/" + url.PathEscape(m.MBID) + "/front-500", nil
	}
	if !c.mbs || m.Artist == "" || egress.Off(ctx, "musicbrainz") {
		return "", nil
	}
	id, _, err := c.releaseGroup(ctx, m.Name, m.Artist)
	if err == errPaused { // paused earlier: quietly nothing; a fresh 503 counts as a failure, so the album is tried again soon
		return "", nil
	}
	if err != nil || id == "" {
		return "", err
	}
	return c.ep.CAA + "/release-group/" + id + "/front-500", nil
}

// errPaused: MusicBrainz answered 503 (just now or not long ago), so it is left alone for a while.
var errPaused = errors.New("MusicBrainz paused: it just returned a 503")

// These gaps space out requests: MusicBrainz allows 1 per second (or answers 503), Apple about 20 a minute.
// Spotify does not publish its limits, but asks to avoid bursts.
var mbGap, itunesGap, spotifyGap = 1100 * time.Millisecond, 3 * time.Second, time.Second

// mbPause: how long MusicBrainz is left alone after a 503 (it answers that while it is too busy).
const mbPause = 5 * time.Minute

// mb asks MusicBrainz for path (after its base URL) into v; after a 503 it pauses an hour.
func (c *caa) mb(ctx context.Context, path string, v any) error {
	c.mbMu.Lock()
	paused := time.Now().Before(c.mbPause)
	c.mbMu.Unlock()
	if paused {
		return errPaused
	}
	if !c.mbGate.wait(ctx, mbGap) {
		return ctx.Err()
	}
	err := getJSON(egress.To(ctx, "musicbrainz"), c.hc, c.ep.MusicBrainz+path, v)
	if err != nil && strings.Contains(err.Error(), "status 503") {
		c.mbMu.Lock()
		c.mbPause = time.Now().Add(mbPause)
		c.mbMu.Unlock()
		return fmt.Errorf("%w (%v)", errPaused, err)
	}
	return err
}

// releaseGroup searches MusicBrainz for an album; only a near-certain hit (score 95+) counts.
// It returns the release group's id and the date of its first release ("" when unknown).
func (c *caa) releaseGroup(ctx context.Context, name, artist string) (id, date string, err error) {
	q := fmt.Sprintf(`releasegroup:"%s" AND artist:"%s"`, lucene(name), lucene(artist))
	var r struct {
		RG []struct {
			ID    string `json:"id"`
			Score int    `json:"score"`
			Date  string `json:"first-release-date"`
		} `json:"release-groups"`
	}
	if err := c.mb(ctx, "/release-group?fmt=json&limit=1&query="+url.QueryEscape(q), &r); err != nil {
		return "", "", err
	}
	if len(r.RG) == 0 || r.RG[0].Score < 95 {
		return "", "", nil
	}
	return r.RG[0].ID, r.RG[0].Date, nil
}

// lucene escapes a value for a quoted MusicBrainz search term.
func lucene(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }

// spotify uses the client-credentials flow (no user login): only public search.
type spotify struct {
	ep  Endpoints
	hc  *http.Client
	mu  sync.Mutex
	tok string
	exp time.Time

	gate    gate
	pauseMu sync.Mutex
	pause   time.Time // after a 429: no requests before this time
}

// pausedError: the source is left alone until a given time because it got too many requests.
type pausedError struct {
	until time.Time
	fresh bool // the source said so just now, as opposed to a pause that was already running
}

func (p *pausedError) Error() string {
	return "too many requests, paused until " + p.until.Format(time.RFC3339)
}

// Without a usable Retry-After a pause lasts spotifyPause; maxPause keeps an absurd value from switching the source off.
const spotifyPause, maxPause = 5 * time.Minute, 7 * 24 * time.Hour

// retryAfter reads a Retry-After header: a number of seconds or a date.
func retryAfter(h string, now time.Time) time.Duration {
	h = strings.TrimSpace(h)
	d := spotifyPause
	if n, err := strconv.ParseInt(h, 10, 64); err == nil && n > 0 {
		d = time.Duration(min(n, int64(maxPause/time.Second))) * time.Second
	} else if at, err := http.ParseTime(h); err == nil && at.After(now) {
		d = at.Sub(now)
	}
	return min(d, maxPause)
}

// paused returns an error while Spotify has to be left alone.
func (sp *spotify) paused() error {
	sp.pauseMu.Lock()
	defer sp.pauseMu.Unlock()
	if time.Now().Before(sp.pause) {
		return &pausedError{until: sp.pause}
	}
	return nil
}

// tooMany starts a pause for as long as Spotify asks in its 429 response.
func (sp *spotify) tooMany(resp *http.Response) error {
	now := time.Now()
	until := now.Add(retryAfter(resp.Header.Get("Retry-After"), now))
	sp.pauseMu.Lock()
	defer sp.pauseMu.Unlock()
	if until.After(sp.pause) {
		sp.pause = until
	}
	return &pausedError{until: sp.pause, fresh: true}
}

func (sp *spotify) ID() string { return "spotify" }

func (sp *spotify) token(ctx context.Context) (string, error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.tok != "" && time.Now().Before(sp.exp) {
		return sp.tok, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sp.ep.SpotifyAuth, strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(sp.ep.SpotifyID, sp.ep.SpotifySecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := sp.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var t struct {
		Access string `json:"access_token"`
		Expiry int    `json:"expires_in"`
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return "", sp.tooMany(resp)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("spotify login: status %d (is the Client ID/Secret correct?)", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&t); err != nil || t.Access == "" {
		return "", fmt.Errorf("spotify login: unusable response")
	}
	sp.tok, sp.exp = t.Access, time.Now().Add(time.Duration(t.Expiry-60)*time.Second)
	return sp.tok, nil
}

type spImg struct {
	URL string `json:"url"`
}
type spItem struct {
	Name    string  `json:"name"`
	Images  []spImg `json:"images"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
}

func spArtistOK(want string, it spItem) bool {
	for _, a := range it.Artists {
		if artistOK(want, a.Name) {
			return true
		}
	}
	return len(it.Artists) == 0
}

func (sp *spotify) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if err := sp.paused(); err != nil {
		return "", err
	}
	if !sp.gate.wait(ctx, spotifyGap) {
		return "", ctx.Err()
	}
	if err := sp.paused(); err != nil { // another user's lookup may have hit the limit while this one waited
		return "", err
	}
	tok, err := sp.token(ctx)
	if err != nil {
		return "", err
	}
	q, typ := m.Name, "artist"
	if kind == "album" {
		q, typ = fmt.Sprintf(`album:%q artist:%q`, m.Name, m.Artist), "album"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sp.ep.SpotifyAPI+"/search?limit=5&type="+typ+"&q="+url.QueryEscape(q), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := sp.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return "", sp.tooMany(resp)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("spotify search: status %d", resp.StatusCode)
	}
	var r struct {
		Artists struct{ Items []spItem } `json:"artists"`
		Albums  struct{ Items []spItem } `json:"albums"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return "", err
	}
	items := r.Artists.Items
	if kind == "album" {
		items = r.Albums.Items
	}
	for _, it := range items {
		if same(m.Name, it.Name) && len(it.Images) > 0 && (kind != "album" || spArtistOK(m.Artist, it)) {
			return it.Images[0].URL, nil // Spotify returns the largest first
		}
	}
	return "", nil
}

// itunes: Apple's open search (no key) for album covers; Apple has no artist pictures there.
type itunes struct {
	base string
	hc   *http.Client
	gate gate
}

func (i *itunes) ID() string { return "itunes" }

func (i *itunes) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if kind != "album" {
		return "", nil
	}
	h, err := i.album(ctx, m)
	if err != nil || h == nil || h.Art == "" {
		return "", err
	}
	return strings.Replace(h.Art, "100x100bb", "1000x1000bb", 1), nil
}

type itHit struct {
	Collection string `json:"collectionName"`
	Artist     string `json:"artistName"`
	Art        string `json:"artworkUrl100"`
	Released   string `json:"releaseDate"`
}

// album finds the album in Apple's catalogue: the first hit with the same title and artist, nil without one.
func (i *itunes) album(ctx context.Context, m store.Missing) (*itHit, error) {
	if m.Artist == "" {
		return nil, nil
	}
	if !i.gate.wait(ctx, itunesGap) {
		return nil, ctx.Err()
	}
	var r struct {
		Results []itHit `json:"results"`
	}
	u := i.base + "/search?media=music&entity=album&limit=5&term=" + url.QueryEscape(m.Artist+" "+m.Name)
	if err := getJSON(ctx, i.hc, u, &r); err != nil {
		return nil, err
	}
	for k, h := range r.Results {
		if same(m.Name, h.Collection) && artistOK(m.Artist, h.Artist) {
			return &r.Results[k], nil
		}
	}
	return nil, nil
}
