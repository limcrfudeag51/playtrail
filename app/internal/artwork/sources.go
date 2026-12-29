// Package artwork fetches pictures for artists and albums from pluggable sources.
// To add a source: implement Source, ask through a lane (lane.go), compare with Match (match.go) and add it to Sources().
package artwork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

const maxDownload = 12 << 20

// Source returns the URL of a picture for an item, or "" when it has none. An error means: ask again later.
type Source interface {
	ID() string
	Find(ctx context.Context, kind string, m store.Missing) (string, error)
}

// songSource can also find an album through its songs. That works for a compilation, mix or soundtrack, where the album
// has another artist than the song that was played, and for a loose song (store.Missing.Loose), of which the album is unknown.
type songSource interface {
	FindBySong(ctx context.Context, m store.Missing) (string, error)
}

// The gaps between two questions to a service. MusicBrainz allows 1 per second (or answers 503), Apple about 20 a minute,
// Deezer 50 per 5 seconds. Spotify does not publish its limits, but asks to avoid bursts.
var mbGap, itunesGap, spotifyGap, deezerGap = 1100 * time.Millisecond, 3 * time.Second, time.Second, 120 * time.Millisecond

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
		out = append(out, &deezer{base: ep.Deezer, hc: hc})
	}
	if enabled["itunes"] {
		out = append(out, &itunes{base: ep.ITunes, hc: hc})
	}
	return out
}

// deezer: open search (no key) for albums, songs and artist pictures.
type deezer struct {
	base string
	hc   *http.Client
	lane lane
}

func (d *deezer) ID() string { return "deezer" }

type dzHit struct {
	ID          int64
	Name, Title string
	Artist      struct{ Name string }
	Album       struct {
		ID          int64
		Title       string
		CoverXL     string `json:"cover_xl"`
		CoverMedium string `json:"cover_medium"`
	}
	PictureXL     string `json:"picture_xl"`
	PictureMedium string `json:"picture_medium"`
	CoverXL       string `json:"cover_xl"`
	CoverMedium   string `json:"cover_medium"`
}

func (d *deezer) get(ctx context.Context, path string, v any) error {
	var raw json.RawMessage
	if err := d.lane.get(ctx, d.hc, deezerGap, d.base+path, &raw); err != nil {
		return err
	}
	var e struct {
		Error struct {
			Code    int
			Message string
		}
	}
	if json.Unmarshal(raw, &e); e.Error.Message != "" { // Deezer reports errors with status 200
		err := fmt.Errorf("deezer: %s", e.Error.Message)
		if e.Error.Code == 4 || e.Error.Code == 700 { // too many requests, too busy
			return d.lane.pause(time.Minute, err)
		}
		return err
	}
	return json.Unmarshal(raw, v)
}

func (d *deezer) search(ctx context.Context, what, q string) ([]dzHit, error) {
	var r struct{ Data []dzHit }
	err := d.get(ctx, "/search/"+what+"?limit=10&q="+url.QueryEscape(q), &r)
	return r.Data, err
}

// dzPic drops Deezer's address of a picture it does not have: that leads to a grey square.
func dzPic(u string) string {
	if strings.Contains(u, "/cover//") || strings.Contains(u, "/artist//") {
		return ""
	}
	return u
}

// photo drops the cover of an album: Deezer gives that for an artist without a photo.
func (d *deezer) photo(ctx context.Context, artist dzHit) (string, error) {
	u := dzPic(artist.PictureXL)
	if u == "" {
		return "", nil
	}
	var albums struct {
		Data []struct {
			Cover string `json:"md5_image"`
		}
	}
	if err := d.get(ctx, fmt.Sprintf("/artist/%d/albums?limit=300", artist.ID), &albums); err != nil {
		return "", err
	}
	for _, a := range albums.Data {
		if a.Cover != "" && strings.Contains(u, "/artist/"+a.Cover+"/") {
			return "", nil
		}
	}
	return u, nil
}

func (d *deezer) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if kind == "artist" {
		hits, err := d.search(ctx, "artist", m.Name)
		for _, h := range hits {
			if same(m.Name, h.Name) {
				return d.photo(ctx, h)
			}
		}
		return "", err
	}
	// search strictly first, then loosely (titles with ":" or "(" break the strict query)
	for _, q := range []string{fmt.Sprintf(`artist:"%s" album:"%s"`, m.Artist, m.Name), m.Artist + " " + bare(m.Name)} {
		hits, err := d.search(ctx, "album", q)
		if err != nil {
			return "", err
		}
		for _, i := range Match(m, len(hits), func(i int) (string, string) { return hits[i].Title, hits[i].Artist.Name }) {
			if u := dzPic(hits[i].CoverXL); u != "" {
				return u, nil
			}
		}
	}
	return "", nil
}

// FindBySong only looks for loose songs: Deezer's songs did not lead to other albums than its albums do.
func (d *deezer) FindBySong(ctx context.Context, m store.Missing) (string, error) {
	if !m.Loose {
		return "", nil
	}
	hits, err := d.search(ctx, "track", m.Artist+" "+bare(m.Name))
	if err != nil {
		return "", err
	}
	seen := map[int64]bool{}
	for _, i := range Match(m, len(hits), func(i int) (string, string) { return hits[i].Title, hits[i].Artist.Name }) {
		id := hits[i].Album.ID
		if seen[id] || len(seen) == 3 {
			continue
		}
		seen[id] = true
		var a dzHit
		if err := d.get(ctx, fmt.Sprintf("/album/%d", id), &a); err != nil {
			return "", err
		}
		if u := dzPic(a.CoverXL); u != "" && a.Artist.Name != "" && artistOK(m.Artist, a.Artist.Name) { // the artist's own album, not a hits collection
			return u, nil
		}
	}
	return "", nil
}

// caa is the Cover Art Archive. It only knows MusicBrainz ids, so without one MusicBrainz is searched first.
type caa struct {
	ep           Endpoints
	hc           *http.Client
	mbs          bool // whether MusicBrainz may be asked
	covers, lane lane // of the archive and of MusicBrainz
}

func (c *caa) ID() string { return "caa" }

// mayMB reports whether MusicBrainz may be asked, by the server and by this account.
func (c *caa) mayMB(ctx context.Context) bool { return c.mbs && !egress.Off(ctx, "musicbrainz") }

// Find only handles albums: the Cover Art Archive has no artist pictures.
func (c *caa) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if kind != "album" {
		return "", nil
	}
	var g mbGroup
	if m.MBID != "" {
		if u, err := c.front(ctx, "release", m.MBID); u != "" || err != nil || !c.mayMB(ctx) {
			return u, err
		}
		var err error // this edition has no cover: another edition of the same album may
		if g, _, err = c.release(ctx, m.MBID); err != nil {
			return "", err
		}
	}
	if g.ID == "" && c.mayMB(ctx) && m.Artist != "" {
		found, err := c.search(ctx, bare(m.Name), m.Artist)
		if err != nil {
			return "", err
		}
		if hits := Match(m, len(found), func(i int) (string, string) { return found[i].Title, found[i].Credit.String() }); len(hits) > 0 {
			g = found[hits[0]]
		}
	}
	return c.front(ctx, "release-group", g.ID)
}

// FindBySong asks MusicBrainz for recordings by this artist on an album with this title. When they are on different
// albums with that title (two mixes named "DJ-Kicks") it is unclear which one was played, so none is used.
func (c *caa) FindBySong(ctx context.Context, m store.Missing) (string, error) {
	if !c.mayMB(ctx) || m.Artist == "" || m.Loose {
		return "", nil
	}
	var r struct {
		Recordings []struct {
			Credit   mbCredit `json:"artist-credit"`
			Releases []struct {
				Title string
				Group mbGroup `json:"release-group"`
			}
		}
	}
	q := fmt.Sprintf(`artist:"%s" AND release:"%s"`, lucene(m.Artist), lucene(bare(m.Name)))
	if err := c.mb(ctx, "/recording?fmt=json&limit=25&query="+url.QueryEscape(q), &r); err != nil {
		return "", err
	}
	type hit struct{ title, artist, group string }
	var hits []hit
	for _, rec := range r.Recordings {
		for _, rel := range rec.Releases {
			hits = append(hits, hit{rel.Title, rec.Credit.String(), rel.Group.ID})
		}
	}
	group := ""
	for _, i := range Match(m, len(hits), func(i int) (string, string) { return hits[i].title, hits[i].artist }) {
		if group != "" && group != hits[i].group {
			return "", nil
		}
		group = hits[i].group
	}
	return c.front(ctx, "release-group", group)
}

// front is the address of the front cover, or "" when the archive does not have it.
func (c *caa) front(ctx context.Context, what, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	u := c.ep.CAA + "/" + what + "/" + url.PathEscape(id) + "/front-500"
	req, err := http.NewRequest(http.MethodHead, u, nil)
	if err != nil {
		return "", err
	}
	if err := c.covers.ask(ctx, c.hc, 0, req, nil); err == errNone {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return u, nil
}

// mbGroup is a MusicBrainz release group: all editions of one album.
type mbGroup struct {
	ID, Title string
	Score     int
	Date      string   `json:"first-release-date"`
	Credit    mbCredit `json:"artist-credit"`
}

type mbCredit []struct {
	Name, JoinPhrase string
	Artist           struct{ ID, Name string }
}

func (c mbCredit) String() (s string) {
	for _, a := range c {
		s += a.Name + a.JoinPhrase
	}
	return s
}

// mb asks MusicBrainz for path (after its base URL) into v.
func (c *caa) mb(ctx context.Context, path string, v any) error {
	return c.lane.get(egress.To(ctx, "musicbrainz"), c.hc, mbGap, c.ep.MusicBrainz+path, v)
}

// release returns the group a release belongs to and the date of the release itself; both empty for an unknown id.
func (c *caa) release(ctx context.Context, mbid string) (g mbGroup, date string, err error) {
	var r struct {
		Date  string
		Group mbGroup `json:"release-group"`
	}
	if err = c.mb(ctx, "/release/"+url.PathEscape(mbid)+"?inc=release-groups&fmt=json", &r); err == errNone {
		err = nil
	}
	return r.Group, r.Date, err
}

// search returns the albums MusicBrainz finds, best first; only near-certain hits (score 95+) count.
func (c *caa) search(ctx context.Context, name, artist string) (out []mbGroup, err error) {
	found, err := c.groups(ctx, fmt.Sprintf(`releasegroup:"%s" AND artist:"%s"`, lucene(name), lucene(artist)))
	for _, g := range found {
		if g.Score >= 95 {
			out = append(out, g)
		}
	}
	return out, err
}

// groups returns everything MusicBrainz finds with a question in its own search language.
func (c *caa) groups(ctx context.Context, q string) ([]mbGroup, error) {
	var r struct {
		Groups []mbGroup `json:"release-groups"`
	}
	err := c.mb(ctx, "/release-group?fmt=json&limit=10&query="+url.QueryEscape(q), &r)
	return r.Groups, err
}

// lucene escapes a value for a quoted MusicBrainz search term.
func lucene(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }

// spotify uses the client-credentials flow (no user login): only public search.
type spotify struct {
	ep   Endpoints
	hc   *http.Client
	lane lane
	mu   sync.Mutex
	tok  string
	exp  time.Time
}

func (sp *spotify) ID() string { return "spotify" }

func (sp *spotify) token(ctx context.Context) (string, error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.tok != "" && time.Now().Before(sp.exp) {
		return sp.tok, nil
	}
	req, err := http.NewRequest(http.MethodPost, sp.ep.SpotifyAuth, strings.NewReader("grant_type=client_credentials"))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(sp.ep.SpotifyID, sp.ep.SpotifySecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var t struct {
		Access string `json:"access_token"`
		Expiry int    `json:"expires_in"`
	}
	if err := sp.lane.ask(ctx, sp.hc, 0, req, &t); err != nil {
		return "", fmt.Errorf("spotify login (is the Client ID/Secret correct?): %w", err)
	}
	if t.Access == "" {
		return "", errors.New("spotify login: unusable response")
	}
	sp.tok, sp.exp = t.Access, time.Now().Add(time.Duration(t.Expiry-60)*time.Second)
	return sp.tok, nil
}

type spItem struct {
	Name    string
	Images  []struct{ URL string }
	Artists []struct{ Name string }
}

func (it spItem) artist() string {
	names := make([]string, len(it.Artists))
	for i, a := range it.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

func (sp *spotify) search(ctx context.Context, kind, q string, limit int) (artists, albums []spItem, err error) {
	tok, err := sp.token(ctx)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/search?limit=%d&type=%s&q=%s", sp.ep.SpotifyAPI, limit, kind, url.QueryEscape(q)), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	var r struct{ Artists, Albums struct{ Items []spItem } }
	err = sp.lane.ask(ctx, sp.hc, spotifyGap, req, &r)
	return r.Artists.Items, r.Albums.Items, err
}

func (sp *spotify) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	q := m.Name
	if kind == "album" {
		q = fmt.Sprintf(`album:%q artist:%q`, m.Name, m.Artist)
	}
	artists, items, err := sp.search(ctx, kind, q, 5)
	if err != nil {
		return "", err
	}
	hits := Match(m, len(items), func(i int) (string, string) { return items[i].Name, items[i].artist() })
	if kind == "artist" {
		items = artists
		for i, it := range items {
			if same(m.Name, it.Name) {
				hits = append(hits, i)
			}
		}
	}
	for _, i := range hits {
		if len(items[i].Images) > 0 {
			return items[i].Images[0].URL, nil // Spotify returns the largest first
		}
	}
	return "", nil
}

// itunes: Apple's open search (no key) for album covers; Apple has no artist pictures there.
type itunes struct {
	base string
	hc   *http.Client
	lane lane
}

func (i *itunes) ID() string { return "itunes" }

type itHit struct {
	Track       string `json:"trackName"`
	Collection  string `json:"collectionName"`
	Artist      string `json:"artistName"`
	AlbumArtist string `json:"collectionArtistName"` // only when it is not Artist
	Art         string `json:"artworkUrl100"`
	Released    string `json:"releaseDate"`
}

func (h itHit) cover() string { return strings.Replace(h.Art, "100x100bb", "1000x1000bb", 1) }

func (i *itunes) search(ctx context.Context, entity string, limit int, term string) ([]itHit, error) {
	var r struct{ Results []itHit }
	u := fmt.Sprintf("%s/search?media=music&entity=%s&limit=%d&term=%s", i.base, entity, limit, url.QueryEscape(term))
	err := i.lane.get(ctx, i.hc, itunesGap, u, &r)
	return r.Results, err
}

// album finds the album in Apple's catalogue; nil without one.
func (i *itunes) album(ctx context.Context, m store.Missing) (*itHit, error) {
	if m.Artist == "" {
		return nil, nil
	}
	found, err := i.search(ctx, "album", 10, m.Artist+" "+m.Name)
	if hits := Match(m, len(found), func(k int) (string, string) { return found[k].Collection, found[k].Artist }); len(hits) > 0 {
		return &found[hits[0]], err
	}
	return nil, err
}

func (i *itunes) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	if kind != "album" {
		return "", nil
	}
	h, err := i.album(ctx, m)
	if err != nil || h == nil {
		return "", err
	}
	return h.cover(), nil
}

func (i *itunes) FindBySong(ctx context.Context, m store.Missing) (string, error) {
	if m.Artist == "" {
		return "", nil
	}
	songs, err := i.search(ctx, "song", 25, m.Artist+" "+bare(m.Name))
	if err != nil {
		return "", err
	}
	if m.Loose {
		for _, k := range Match(m, len(songs), func(k int) (string, string) { return songs[k].Track, songs[k].Artist }) {
			if s := songs[k]; s.Art != "" && (s.AlbumArtist == "" || artistOK(m.Artist, s.AlbumArtist)) { // the artist's own album, not a hits collection
				return s.cover(), nil
			}
		}
		return "", nil
	}
	cover, by := "", ""
	for n, k := range Match(m, len(songs), func(k int) (string, string) { return songs[k].Collection, songs[k].Artist }) {
		if n == 0 {
			cover, by = songs[k].cover(), plain(songs[k].AlbumArtist)
		} else if plain(songs[k].AlbumArtist) != by { // different albums with this title
			return "", nil
		}
	}
	return cover, nil
}
