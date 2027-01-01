package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// The play button: where a track, album or artist is on Spotify. ListenBrainz knows the tracks, and the public page of
// a track names its album and artist, so this needs no key and no login. Found links stay in the table links.
var (
	spLabs = "https://labs.api.listenbrainz.org/spotify-id-from-metadata/json"
	spPage = "https://open.spotify.com/track/"

	spID     = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)
	spAlbum  = regexp.MustCompile(`"music:album" content="https://open\.spotify\.com/album/([0-9A-Za-z]{22})"`)
	spArtist = regexp.MustCompile(`"music:musician" content="https://open\.spotify\.com/artist/([0-9A-Za-z]{22})"/?>\s*<meta name="music:musician_description" content="([^"]*)"`)
	spAbout  = regexp.MustCompile(`"og:description" content="([^"]*)"`)
)

const (
	spService = "play"
	spTries   = 3               // tracks tried for an album or artist
	spRest    = 2 * time.Second // between 2 lookups for visitors
	spWait    = 10 * time.Second
)

// spSongs are the tracks to look for, the most played first: ?1 is the item.
var spSongs = map[string]string{
	"track":  `t.id=?1`,
	"album":  `t.album_id=?1`,
	"artist": `t.id IN (SELECT track_id FROM track_artists WHERE artist_id=?1 AND is_primary=1)`,
}

type spSong struct{ artist, album, title string }

func (s *Server) apiSpotify(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), pathID(r)
	where, ok := spSongs[kind]
	if !ok {
		jsonErr(w, 404, "Not found")
		return
	}
	songs, err := s.spotifySongs(where, id)
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	if len(songs) == 0 {
		jsonErr(w, 404, "Not found")
		return
	}
	found, err := s.spotifyID(r, kind, id, songs)
	if err != nil {
		s.Log.Warn("spotify link", "err", err)
	}
	if found != "" {
		jsonOK(w, map[string]string{"app": "spotify:" + kind + ":" + found, "web": "https://open.spotify.com/" + kind + "/" + found})
		return
	}
	q := songs[0].artist
	if kind == "album" {
		q += " " + songs[0].album
	} else if kind == "track" {
		q += " " + songs[0].title
	}
	q = url.PathEscape(q)
	jsonOK(w, map[string]string{"app": "spotify:search:" + q, "web": "https://open.spotify.com/search/" + q})
}

func (s *Server) spotifySongs(where string, id int64) ([]spSong, error) {
	rows, err := s.St.DB.Query(`SELECT coalesce((SELECT a.name FROM track_artists ta JOIN artists a ON a.id=ta.artist_id WHERE ta.track_id=t.id ORDER BY ta.is_primary DESC, a.id LIMIT 1),''), b.title, t.title
		FROM tracks t JOIN albums b ON b.id=t.album_id LEFT JOIN track_stats x ON x.track_id=t.id WHERE `+where+` ORDER BY x.plays DESC, t.id LIMIT ?2`, id, spTries)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []spSong
	for rows.Next() {
		var g spSong
		if err := rows.Scan(&g.artist, &g.album, &g.title); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// spotifyID gives the remembered id or looks it up; empty when it is not found.
func (s *Server) spotifyID(r *http.Request, kind string, id int64, songs []spSong) (string, error) {
	known := func() string {
		var v string
		_ = s.St.DB.QueryRow(`SELECT spotify FROM links WHERE kind=? AND item_id=?`, kind, id).Scan(&v)
		if !spID.MatchString(v) {
			return ""
		}
		return v
	}
	if v := known(); v != "" || !s.May(spService) {
		return v, nil
	}
	if s.authed(r) {
		s.spMu.Lock()
	} else if !s.spMu.TryLock() { // visitors do not hold each other or the owner up
		return "", nil
	}
	defer s.spMu.Unlock()
	if v := known(); v != "" {
		return v, nil
	}
	if !s.authed(r) && time.Since(s.spLast) < spRest {
		return "", nil
	}
	defer func() { s.spLast = time.Now() }()
	ctx, cancel := context.WithTimeout(egress.To(r.Context(), spService), spWait)
	defer cancel()
	for _, g := range songs {
		found, err := s.findSpotify(ctx, kind, g)
		if err != nil {
			return "", err
		}
		if found != "" {
			_, err = s.St.DB.Exec(`INSERT INTO links(kind,item_id,spotify) VALUES(?,?,?) ON CONFLICT(kind,item_id) DO UPDATE SET spotify=excluded.spotify`, kind, id, found)
			return found, err
		}
	}
	return "", nil
}

func (s *Server) findSpotify(ctx context.Context, kind string, g spSong) (string, error) {
	q := url.Values{"artist_name": {g.artist}, "release_name": {g.album}, "track_name": {g.title}}
	body, err := s.getSpotify(ctx, spLabs+"?"+q.Encode())
	if err != nil {
		return "", err
	}
	var got []struct {
		IDs []string `json:"spotify_track_ids"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		return "", errors.New("listenbrainz: unusable answer")
	}
	if len(got) == 0 || len(got[0].IDs) == 0 || !spID.MatchString(got[0].IDs[0]) {
		return "", nil
	}
	track := got[0].IDs[0]
	if kind == "track" {
		return track, nil
	}
	if body, err = s.getSpotify(ctx, spPage+track); err != nil {
		return "", err
	}
	if kind == "album" {
		return pageAlbum(string(body), g), nil
	}
	return pageArtist(string(body), g), nil
}

func (s *Server) getSpotify(ctx context.Context, addr string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", req.URL.Host, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// pageAlbum reads the album from the page of a track: its description is "artist · album · Song · year".
func pageAlbum(page string, g spSong) string {
	id, about := spAlbum.FindStringSubmatch(page), spAbout.FindStringSubmatch(page)
	if id == nil || about == nil || !strings.Contains(store.Key(html.UnescapeString(about[1])), " · "+store.Key(g.album)+" · ") {
		return "" // the same track on another album
	}
	return id[1]
}

func pageArtist(page string, g spSong) string {
	for _, m := range spArtist.FindAllStringSubmatch(page, -1) {
		if store.Key(html.UnescapeString(m[2])) == store.Key(g.artist) {
			return m[1]
		}
	}
	return ""
}
