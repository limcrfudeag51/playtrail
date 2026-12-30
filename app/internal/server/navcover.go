package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
	"playtrail/internal/subsonic"
	"playtrail/internal/textnorm"
)

// kickArt looks for missing pictures right away instead of at the next minute.
func (s *Server) kickArt() {
	if s.Art != nil {
		s.Art.Kick()
	}
}

// navidromeCoverLater runs navidromeCover and navidromeArtistPicture in the background, so a play or scrobble is never held up by them.
// What Navidrome does not have is then looked up online.
func (s *Server) navidromeCoverLater(l store.Listen, coverID string) {
	if base, _ := s.subsonic(); s.Art == nil || base == "" {
		s.kickArt()
		return
	}
	s.jobs.Add(1)
	go func() {
		defer s.jobs.Done()
		ctx, cancel := context.WithTimeout(s.Ctx(), 30*time.Second)
		defer cancel()
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		s.navidromeCover(ctx, l, coverID)
		s.navidromeArtistPicture(ctx, l)
		s.kickArt() // only now, so an online picture never replaces the one from Navidrome
	}()
}

// navidromeCover gives the album of a listen played via Navidrome the cover Navidrome has: the user's own
// library beats anything found online. coverID comes from the now-playing list; without it the song is looked up.
// The applied id is remembered per album, so a cover is fetched once, and changed again only when Navidrome's changes.
func (s *Server) navidromeCover(ctx context.Context, l store.Listen, coverID string) {
	base, params := s.subsonic()
	if s.Art == nil || base == "" || len(l.Artists) == 0 {
		return
	}
	_, album, _, _, ok := s.St.FindNowPlaying(l)
	if !ok || s.St.PictureDecision("album", album) != "" { // someone chose the picture: that goes first
		return
	}
	m, err := s.St.MissingFor("album", album)
	if err != nil {
		return
	}
	base = strings.TrimRight(base, "/")
	hc := s.nd
	key := store.NavidromeCoverKey(album)
	blurry := s.blurryCover(album)
	if coverID == "" {
		if s.St.Setting(key, "") != "" && s.St.Image("album", album) != "" && !blurry {
			return // already has its Navidrome cover; a changed cover arrives with the next now-playing play
		}
		coverID = findCoverID(ctx, hc, base, params, l)
	}
	if coverID == "" || (s.St.Setting(key, "") == coverID && s.St.Image("album", album) != "" && !blurry) {
		return
	}
	raw, err := coverPicture(ctx, hc, base, params, coverID)
	if err == nil {
		s.fullCover.Store(album, true)
		var id string
		if id, err = s.Art.FromBytes(raw); err == nil {
			m.Image = s.St.Image("album", album) // Navidrome's cover replaces whatever is there now
			var set bool
			if set, err = s.St.SetFoundImage("album", m, id); !set {
				s.St.DeleteUnreferencedImage(s.Art.Dir, id) // not linked: don't leave the files behind
			} else {
				if m.Image != "" {
					s.St.DeleteUnreferencedImage(s.Art.Dir, m.Image)
				}
				err = s.St.SetSetting(key, coverID)
				s.Changed()
			}
		}
	}
	s.Log.Info("navidrome cover", "album", l.Album, "track", l.Track, "err", err)
}

// blurryCover: up to 0.6.0-beta.7 a cover from Navidrome was stored at 300 pixels. Such an album gets it again with its next play,
// once per start of the server, because Navidrome itself may have nothing larger.
func (s *Server) blurryCover(album int64) bool {
	if _, tried := s.fullCover.Load(album); tried {
		return false
	}
	p := imageFile(s.Cfg.DataDir, s.St.Image("album", album), 640)
	return p != "" && strings.HasPrefix(filepath.Base(p), "300x")
}

// findCoverID searches Navidrome for the song and returns the cover id of the hit with the same title and artist.
func findCoverID(ctx context.Context, hc *http.Client, base, params string, l store.Listen) string {
	found, err := navSearch(ctx, hc, base, params, l.Track, 0, 0, 10)
	if err != nil {
		return ""
	}
	lead := store.Key(textnorm.LeadArtist(l.Artists[0]))
	for _, sg := range found.Song {
		if store.Key(sg.Title) == store.Key(l.Track) && store.Key(textnorm.LeadArtist(sg.Artist)) == lead && (l.Album == "" || store.Key(sg.Album) == store.Key(l.Album) || sg.Album == "") {
			return sg.CoverArt
		}
	}
	return ""
}

// navLibrary lets the picture fetcher ask Navidrome for albums that are not playing now, such as an imported history.
type navLibrary struct{ s *Server }

// Library is the user's own music library, for artwork.Fetcher.
func (s *Server) Library() artwork.Library { return navLibrary{s} }

func (n navLibrary) Connected() bool {
	base, _ := n.s.subsonic()
	return base != ""
}

func (n navLibrary) Cover(ctx context.Context, m store.Missing) (raw []byte, id string, err error) {
	base, params := n.s.subsonic()
	if base == "" {
		return nil, "", nil
	}
	base = strings.TrimRight(base, "/")
	found, err := navSearch(ctx, n.s.nd, base, params, m.Name, 0, 10, 50)
	if err != nil {
		return nil, "", err
	}
	if id = albumCoverID(m, found); id == "" {
		return nil, "", nil
	}
	if raw, err = coverPicture(ctx, n.s.nd, base, params, id); err == errNoArt {
		return nil, "", nil
	}
	return raw, id, err
}

// albumCoverID picks the cover of album m: the album itself, or else the one its songs are on (a compilation has another artist).
func albumCoverID(m store.Missing, found navFound) string {
	for _, i := range artwork.Match(m, len(found.Album), func(i int) (string, string) { return found.Album[i].Name, found.Album[i].Artist }) {
		if id := found.Album[i].CoverArt; id != "" {
			return id
		}
	}
	id, album := "", ""
	for n, i := range artwork.Match(m, len(found.Song), func(i int) (string, string) {
		if m.Loose {
			return found.Song[i].Title, found.Song[i].Artist
		}
		return found.Song[i].Album, found.Song[i].Artist
	}) {
		sg := found.Song[i]
		if n > 0 && sg.AlbumID != album && !m.Loose { // different albums with this title
			return ""
		}
		if id == "" {
			id, album = sg.CoverArt, sg.AlbumID
		}
	}
	return id
}

// navidromeArtistPicture gives the first artist of a listen the picture Navidrome has, when there is none yet.
func (s *Server) navidromeArtistPicture(ctx context.Context, l store.Listen) {
	base, params := s.subsonic()
	if s.Art == nil || base == "" {
		return
	}
	artist, name, ok := s.St.FirstArtist(l)
	if !ok || s.St.Image("artist", artist) != "" || s.St.PictureDecision("artist", artist) == store.PictureNone {
		return
	}
	m, err := s.St.MissingFor("artist", artist)
	if err != nil {
		return
	}
	base = strings.TrimRight(base, "/")
	coverID, found := findArtistCoverID(ctx, s.nd, base, params, name)
	if first := textnorm.FirstJoinedArtist(name); !found && first != "" { // "A & B" is not in Navidrome: use the picture of the first name
		coverID, _ = findArtistCoverID(ctx, s.nd, base, params, first)
	}
	if coverID == "" {
		return
	}
	var id string
	raw, err := coverPicture(ctx, s.nd, base, params, coverID)
	if err == nil {
		id, err = s.Art.FromBytes(raw)
	}
	if err == nil {
		var set bool
		if set, err = s.St.SetFoundImage("artist", m, id); !set {
			s.St.DeleteUnreferencedImage(s.Art.Dir, id)
		} else {
			s.Changed()
		}
	}
	s.Log.Info("navidrome artist picture", "artist", name, "err", err)
}

// findArtistCoverID searches Navidrome for the artist and returns the cover id of the hit with the same name.
// found is also true when that artist has no picture, or when Navidrome did not answer.
func findArtistCoverID(ctx context.Context, hc *http.Client, base, params, name string) (coverID string, found bool) {
	hits, err := navSearch(ctx, hc, base, params, name, 10, 0, 0)
	if err != nil {
		return "", true
	}
	for _, ar := range hits.Artist {
		if store.Key(ar.Name) == store.Key(name) {
			return ar.CoverArt, true
		}
	}
	return "", false
}

// navFound is what a search in Navidrome returns.
type navFound struct {
	Artist []struct{ Name, CoverArt string }
	Album  []struct{ Name, Artist, CoverArt string }
	Song   []struct{ Title, Artist, Album, AlbumID, CoverArt string }
}

func navSearch(ctx context.Context, hc *http.Client, base, params, query string, artists, albums, songs int) (navFound, error) {
	q := url.Values{"query": {query}, "artistCount": {strconv.Itoa(artists)}, "albumCount": {strconv.Itoa(albums)}, "songCount": {strconv.Itoa(songs)}}
	raw, err := subsonicGet(ctx, hc, base+"/rest/search3", params+"&"+q.Encode()+"&f=json&v=1.13.0&c=playtrail")
	if err != nil {
		return navFound{}, err
	}
	var out struct {
		R struct {
			Status string
			Found  navFound `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return navFound{}, err
	}
	if out.R.Status == "failed" { // e.g. a wrong login, sent with status 200
		return navFound{}, errors.New("Navidrome refused the search")
	}
	return out.R.Found, nil
}

func coverArt(ctx context.Context, hc *http.Client, base, params, id, as string) ([]byte, error) {
	return subsonicGet(ctx, hc, base+"/rest/getCoverArt", params+"&id="+url.QueryEscape(id)+"&v=1.13.0&c=playtrail"+as)
}

// coverPicture downloads a picture in a form Playtrail can read: the original when it can, else one as large as Playtrail stores. WebP is not supported: Navidrome can send any resized
// picture as WebP, but not a JPEG original; a WebP original can come as PNG when it is made square. Its placeholder is always a WebP.
func coverPicture(ctx context.Context, hc *http.Client, base, params, id string) (raw []byte, err error) {
	for _, as := range []string{"", "&size=640", "&size=640&square=true"} {
		if raw, err = coverArt(ctx, hc, base, params, id, as); err != nil || artwork.Readable(raw) {
			break
		}
	}
	return raw, err
}

var errNoArt = errors.New("status 404")

func subsonicGet(ctx context.Context, hc *http.Client, u, params string) ([]byte, error) {
	req, err := subsonic.NewRequest(ctx, u, params)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the address: it holds the login
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNoArt
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
}
