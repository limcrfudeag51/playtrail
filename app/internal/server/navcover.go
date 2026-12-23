package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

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
	if !ok {
		return
	}
	m, err := s.St.MissingFor("album", album)
	if err != nil {
		return
	}
	base = strings.TrimRight(base, "/")
	hc := s.nd
	key := store.NavidromeCoverKey(album)
	if coverID == "" {
		if s.St.Setting(key, "") != "" && s.St.Image("album", album) != "" {
			return // already has its Navidrome cover; a changed cover arrives with the next now-playing play
		}
		coverID = findCoverID(ctx, hc, base, params, l)
	}
	if coverID == "" || (s.St.Setting(key, "") == coverID && s.St.Image("album", album) != "") {
		return
	}
	raw, err := subsonicGet(ctx, hc, base+"/rest/getCoverArt", params+"&id="+url.QueryEscape(coverID)+"&size=600&v=1.13.0&c=playtrail")
	if err == nil {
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

// findCoverID searches Navidrome for the song and returns the cover id of the hit with the same title and artist.
func findCoverID(ctx context.Context, hc *http.Client, base, params string, l store.Listen) string {
	q := url.Values{"query": {l.Track}, "songCount": {"10"}, "albumCount": {"0"}, "artistCount": {"0"}}
	raw, err := subsonicGet(ctx, hc, base+"/rest/search3", params+"&"+q.Encode()+"&f=json&v=1.13.0&c=playtrail")
	if err != nil {
		return ""
	}
	var out struct {
		R struct {
			S struct {
				Song []struct{ Title, Artist, Album, CoverArt string } `json:"song"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return ""
	}
	lead := store.Key(textnorm.LeadArtist(l.Artists[0]))
	for _, sg := range out.R.S.Song {
		if store.Key(sg.Title) == store.Key(l.Track) && store.Key(textnorm.LeadArtist(sg.Artist)) == lead && (l.Album == "" || store.Key(sg.Album) == store.Key(l.Album) || sg.Album == "") {
			return sg.CoverArt
		}
	}
	return ""
}

// navidromeArtistPicture gives the first artist of a listen the picture Navidrome has, when there is none yet.
func (s *Server) navidromeArtistPicture(ctx context.Context, l store.Listen) {
	base, params := s.subsonic()
	if s.Art == nil || base == "" {
		return
	}
	artist, name, ok := s.St.FirstArtist(l)
	if !ok || s.St.Image("artist", artist) != "" {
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
	// WebP is not supported. Navidrome can send any resized picture as WebP, but not a JPEG original; a WebP original
	// can come as PNG when it is made square. Its placeholder is always a WebP.
	for _, as := range []string{"&size=600", "", "&size=600&square=true"} {
		var raw []byte
		if raw, err = subsonicGet(ctx, s.nd, base+"/rest/getCoverArt", params+"&id="+url.QueryEscape(coverID)+"&v=1.13.0&c=playtrail"+as); err != nil {
			break
		}
		if id, err = s.Art.FromBytes(raw); err == nil {
			break
		}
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
	q := url.Values{"query": {name}, "songCount": {"0"}, "albumCount": {"0"}, "artistCount": {"10"}}
	raw, err := subsonicGet(ctx, hc, base+"/rest/search3", params+"&"+q.Encode()+"&f=json&v=1.13.0&c=playtrail")
	if err != nil {
		return "", true
	}
	var out struct {
		R struct {
			S struct {
				Artist []struct{ Name, CoverArt string } `json:"artist"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", true
	}
	for _, ar := range out.R.S.Artist {
		if store.Key(ar.Name) == store.Key(name) {
			return ar.CoverArt, true
		}
	}
	return "", false
}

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
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
}
