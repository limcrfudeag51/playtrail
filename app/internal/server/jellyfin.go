package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// The user's own Jellyfin, for loved songs: its favourites (heartsync.go). The password is only used to log in once;
// what stays here is the token Jellyfin gives for it, which can be taken back there under Dashboard → Devices.

const (
	jfPage = 1000
	jfFind = 500 // songs looked through for one title
)

var (
	jfID       = regexp.MustCompile(`^[0-9A-Za-z-]{16,64}$`)
	errJFReach = errors.New("Jellyfin cannot be reached at this address")
	errJFLogin = errors.New("Jellyfin does not accept this login anymore. Connect it again.")
)

type jfSettings struct{ base, user, id, token string }

func (s *Server) jellyfinOff() bool { return s.St.Setting(offOne+"jellyfin", "") != "" }

// jellyfinSet is the connection as it was filled in, also while it is switched off.
func (s *Server) jellyfinSet() (j jfSettings) {
	err := s.St.DB.QueryRow(`SELECT
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_url'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_user'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_id'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_token'),'')`).Scan(&j.base, &j.user, &j.id, &j.token)
	if err != nil || j.token == "" || s.validateNavidromeURL(j.base) != nil {
		return jfSettings{}
	}
	return j
}

func (s *Server) saveJellyfin(j jfSettings) error {
	_, err := s.St.DB.Exec(`INSERT INTO settings(k,v) VALUES ('jellyfin_url',?),('jellyfin_user',?),('jellyfin_id',?),('jellyfin_token',?)
 ON CONFLICT(k) DO UPDATE SET v=excluded.v`, j.base, j.user, j.id, j.token)
	return err
}

func (s *Server) getJellyfin(w http.ResponseWriter, _ *http.Request) {
	j := s.jellyfinSet()
	jsonOK(w, map[string]any{"url": j.base, "user": j.user, "on": j.token != "", "off": s.jellyfinOff(), "loved": s.heartsOf(jellyfinHearts())})
}

func (s *Server) setJellyfin(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL, User, Password string }
	if !decode(w, r, &in) {
		return
	}
	j := jfSettings{base: strings.TrimRight(strings.TrimSpace(in.URL), "/"), user: strings.TrimSpace(in.User)}
	if err := s.validateNavidromeURL(j.base); err != nil { // the same rules for every server at home
		jsonErr(w, 400, strings.ReplaceAll(err.Error(), "Navidrome", "Jellyfin"))
		return
	}
	if j.user == "" {
		jsonErr(w, 400, "Enter your Jellyfin user name.")
		return
	}
	var out struct {
		AccessToken string
		User        struct{ ID, Name string }
	}
	err := s.jfAsk(r.Context(), j, "POST", "/Users/AuthenticateByName", map[string]string{"Username": j.user, "Pw": in.Password}, &out)
	if errors.Is(err, errHTTPS) {
		jsonErr(w, 400, strings.ReplaceAll(err.Error(), "Navidrome", "Jellyfin"))
		return
	}
	if errors.Is(err, errJFLogin) {
		jsonErr(w, 400, "Wrong username or password")
		return
	}
	if err != nil || !jfID.MatchString(out.AccessToken) || !jfID.MatchString(out.User.ID) {
		jsonErr(w, 400, errJFReach.Error())
		return
	}
	old := s.jellyfinSet()
	if old.token == "" { // a new connection starts switched on
		_ = s.St.DeleteSetting(offOne + "jellyfin")
	}
	j.id, j.token = out.User.ID, out.AccessToken
	if out.User.Name != "" {
		j.user = out.User.Name
	}
	if err := s.saveJellyfin(j); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.logOutJellyfin(old)
	_ = s.St.DeleteSetting(jellyfinHearts().pre + "_status")
	s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) clearJellyfin(w http.ResponseWriter, _ *http.Request) {
	old := s.jellyfinSet()
	if err := s.saveJellyfin(jfSettings{}); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.logOutJellyfin(old)
	jsonOK(w, map[string]any{"ok": true})
}

// logOutJellyfin makes a token that is no longer used worthless.
func (s *Server) logOutJellyfin(old jfSettings) {
	if old.token != "" {
		s.jobs.Go(func() { _ = s.jfAsk(s.Ctx(), old, "POST", "/Sessions/Logout", nil, nil) })
	}
}

// jellyfinNow checks the connection and brings the hearts in line right away.
func (s *Server) jellyfinNow(w http.ResponseWriter, r *http.Request) {
	j := s.jellyfinSet()
	if j.token == "" || s.jellyfinOff() {
		jsonErr(w, 409, "Not connected")
		return
	}
	if err := s.jfAsk(r.Context(), j, "GET", "/Users/Me", nil, nil); err != nil {
		jsonErr(w, 502, err.Error())
		return
	}
	before, _ := s.St.LovedCount()
	if !s.syncHearts(r.Context(), []heartService{jellyfinHearts()}) {
		jsonOK(w, map[string]any{"running": true})
		return
	}
	after, _ := s.St.LovedCount()
	jsonOK(w, map[string]any{"status": map[string]any{"added": max(0, after-before), "error": s.St.Setting(jellyfinHearts().pre+"_status", "")}})
}

// ---------- favourites ----------

func jellyfinHearts() heartService {
	return heartService{id: "jellyfin", pre: "loved_jellyfin", every: 30, batch: 200, pull: (*Server).pullFavourites, send: (*Server).sendFavourite,
		account: func(s *Server) string {
			j := s.jellyfinSet()
			if j.token == "" || s.jellyfinOff() {
				return ""
			}
			return j.id + " " + j.base
		}}
}

type jfSong struct {
	ID, Name, AlbumArtist string
	Artists               []string
	UserData              struct{ IsFavorite bool }
}

func (x jfSong) artist() string {
	if len(x.Artists) > 0 {
		return x.Artists[0]
	}
	return x.AlbumArtist
}

// pullFavourites takes over the favourite songs. Jellyfin does not say since when they are.
func (s *Server) pullFavourites(ctx context.Context, still func() bool) error {
	j := s.jellyfinSet()
	songs := []store.Loved{}
	for total := 1; len(songs) < total; {
		part, n, err := s.jfSongs(ctx, j, url.Values{"isFavorite": {"true"}, "sortBy": {"SortName"}, "startIndex": {strconv.Itoa(len(songs))}, "limit": {strconv.Itoa(jfPage)}})
		if err != nil {
			return err
		}
		if total = n; len(part) == 0 {
			break
		}
		for _, x := range part {
			songs = append(songs, store.Loved{Artists: textnorm.SplitArtists(x.artist()), Title: x.Name})
		}
	}
	return s.takeLibrary(ctx, "jellyfin", songs, func(ctx context.Context, c store.LovedChange) (bool, error) {
		found, err := s.jfFindSong(ctx, j, c)
		return len(found) > 0, err
	}, still)
}

// sendFavourite makes the song a favourite, or no longer one on every album it is on.
func (s *Server) sendFavourite(ctx context.Context, c store.LovedChange) error {
	j := s.jellyfinSet()
	found, err := s.jfFindSong(ctx, j, c)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errNoSong
	}
	favourite := func(x jfSong) bool { return x.UserData.IsFavorite }
	if c.Love {
		if slices.ContainsFunc(found, favourite) {
			return nil
		}
		return s.jfAsk(ctx, j, "POST", "/UserFavoriteItems/"+found[0].ID+"?userId="+j.id, nil, nil)
	}
	for _, x := range found {
		if favourite(x) {
			if err := s.jfAsk(ctx, j, "DELETE", "/UserFavoriteItems/"+x.ID+"?userId="+j.id, nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) jfFindSong(ctx context.Context, j jfSettings, c store.LovedChange) ([]jfSong, error) {
	found, _, err := s.jfSongs(ctx, j, url.Values{"searchTerm": {c.Title}, "enableUserData": {"true"}, "limit": {strconv.Itoa(jfFind)}})
	return slices.DeleteFunc(found, func(x jfSong) bool { return !jfID.MatchString(x.ID) || !oneOf(c, x.artist(), x.Name) }), err
}

// jfSongs lists songs in the library, and how many there are in all.
func (s *Server) jfSongs(ctx context.Context, j jfSettings, q url.Values) ([]jfSong, int, error) {
	q.Set("userId", j.id)
	q.Set("includeItemTypes", "Audio")
	q.Set("recursive", "true")
	q.Set("enableImages", "false")
	if !q.Has("enableUserData") {
		q.Set("enableUserData", "false")
	}
	var out struct {
		Items            []jfSong
		TotalRecordCount int
	}
	err := s.jfAsk(ctx, j, "GET", "/Items?"+q.Encode(), nil, &out)
	return out.Items, out.TotalRecordCount, err
}

// jfAsk sends one request to Jellyfin and reads its answer into out.
func (s *Server) jfAsk(ctx context.Context, j jfSettings, method, path string, body, out any) error {
	var send io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, j.base+path, send)
	if err != nil {
		return errJFReach
	}
	auth := `MediaBrowser Client="Playtrail", Device="Playtrail", Version="1"`
	if j.token != "" {
		auth += `, Token="` + j.token + `"`
	} else {
		auth += `, DeviceId="playtrail-` + randToken(9) + `"` // a login takes the place of the earlier one with this id
	}
	req.Header.Set("Authorization", auth)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.nd.Do(req)
	if errors.Is(err, errHTTPS) {
		return errHTTPS
	}
	if err != nil {
		return errJFReach
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errJFLogin
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 || out != nil && json.NewDecoder(io.LimitReader(resp.Body, 20<<20)).Decode(out) != nil {
		return errJFReach
	}
	return nil
}
