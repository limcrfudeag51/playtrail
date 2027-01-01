package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// Loved songs and the stars in Navidrome (heartsync.go).

var (
	errNavAnswer = errors.New("Navidrome cannot be reached at this address")
	errNavLogin  = errors.New("Navidrome does not accept this login anymore. Connect it again.")
)

func navidromeHearts() heartService {
	return heartService{id: "navidrome", pre: "loved_navidrome", every: 30, batch: 200, pull: (*Server).pullStars, send: (*Server).sendStar,
		account: func(s *Server) string {
			base, params := s.subsonic()
			if base == "" {
				return ""
			}
			q, _ := url.ParseQuery(params)
			return q.Get("u") + " " + strings.TrimRight(base, "/")
		}}
}

type navSong struct {
	ID, Title, Artist string
	Artists           []struct{ Name string }
	Starred           time.Time
}

// artist is the first name the song is credited to, as a loved song is kept under.
func (x navSong) artist() string {
	if len(x.Artists) > 0 {
		return x.Artists[0].Name
	}
	return x.Artist
}

// oneOf reports whether this is the loved song: credited to it first, "A feat. B" counts for A.
func oneOf(c store.LovedChange, artist, title string) bool {
	names := textnorm.SplitArtists(artist)
	return len(names) > 0 && c.Is([]string{names[0], artist}, title)
}

// pullStars takes over the songs with a star.
func (s *Server) pullStars(ctx context.Context, still func() bool) error {
	var out struct {
		Starred struct{ Song []navSong } `json:"starred2"`
	}
	if err := s.navAsk(ctx, "getStarred2", nil, &out); err != nil {
		return err
	}
	songs := make([]store.Loved, 0, len(out.Starred.Song))
	for _, x := range out.Starred.Song {
		l := store.Loved{Artists: textnorm.SplitArtists(x.artist()), Title: x.Title}
		if !x.Starred.IsZero() {
			l.At = x.Starred.Unix()
		}
		songs = append(songs, l)
	}
	return s.takeLibrary(ctx, "navidrome", songs, func(ctx context.Context, c store.LovedChange) (bool, error) {
		found, err := s.navFind(ctx, c)
		return len(found) > 0, err
	}, still)
}

// sendStar stars the song, or takes the star off it on every album it is on.
func (s *Server) sendStar(ctx context.Context, c store.LovedChange) error {
	found, err := s.navFind(ctx, c)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errNoSong
	}
	starred := func(x navSong) bool { return !x.Starred.IsZero() }
	if c.Love {
		if slices.ContainsFunc(found, starred) {
			return nil
		}
		return s.navAsk(ctx, "star", url.Values{"id": {found[0].ID}}, nil)
	}
	ids := url.Values{}
	for _, x := range found {
		if starred(x) {
			ids.Add("id", x.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return s.navAsk(ctx, "unstar", ids, nil)
}

// navFind looks up a loved song in the library; the same song can be on more albums.
func (s *Server) navFind(ctx context.Context, c store.LovedChange) ([]navSong, error) {
	var out struct {
		Found struct{ Song []navSong } `json:"searchResult3"`
	}
	q := url.Values{"query": {c.Title + " " + c.Artist}, "artistCount": {"0"}, "albumCount": {"0"}, "songCount": {"100"}}
	if err := s.navAsk(ctx, "search3", q, &out); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(out.Found.Song, func(x navSong) bool { return !oneOf(c, x.artist(), x.Title) }), nil
}

// navAsk sends one request to Navidrome and reads its answer into out.
func (s *Server) navAsk(ctx context.Context, endpoint string, q url.Values, out any) error {
	base, params := s.subsonic()
	if base == "" {
		return errNavAnswer
	}
	if len(q) > 0 {
		params += "&" + q.Encode()
	}
	raw, err := subsonicGet(ctx, s.nd, strings.TrimRight(base, "/")+"/rest/"+endpoint, params+"&f=json&v=1.13.0&c=playtrail")
	if err != nil {
		s.Log.Warn("navidrome loved songs", "err", err)
		return errNavAnswer
	}
	var full struct {
		R json.RawMessage `json:"subsonic-response"`
	}
	var state struct {
		Status string
		Error  struct{ Code int }
	}
	if json.Unmarshal(raw, &full) != nil || json.Unmarshal(full.R, &state) != nil {
		return errNavAnswer
	}
	if state.Status != "ok" {
		if state.Error.Code >= 40 && state.Error.Code < 50 { // 40-44: about the login
			return errNavLogin
		}
		return errNavAnswer
	}
	if out == nil {
		return nil
	}
	if json.Unmarshal(full.R, out) != nil {
		return errNavAnswer
	}
	return nil
}
