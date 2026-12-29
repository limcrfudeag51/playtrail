package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

// The user's own Jellyfin, for album covers only. Its plays come in through multi-scrobbler or a plugin.

// jellySettings is a connection. userID is empty for an API key, which belongs to the server and not to a user.
type jellySettings struct{ base, user, userID, token string }

// jellySettings reads a single snapshot, so reconnecting cannot mix servers and logins.
func (s *Server) jellySettings() (j jellySettings, err error) {
	err = s.St.DB.QueryRow(`SELECT
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_url'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_user'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_user_id'),''),
 COALESCE((SELECT v FROM settings WHERE k='jellyfin_token'),'')`).Scan(&j.base, &j.user, &j.userID, &j.token)
	return j, err
}

func (s *Server) saveJellySettings(j jellySettings) error {
	_, err := s.St.DB.Exec(`INSERT INTO settings(k,v) VALUES
 ('jellyfin_url',?),('jellyfin_user',?),('jellyfin_user_id',?),('jellyfin_token',?)
 ON CONFLICT(k) DO UPDATE SET v=excluded.v`, j.base, j.user, j.userID, j.token)
	return err
}

// jellyfinOff: switched off under Settings → Connections; the address and login stay.
func (s *Server) jellyfinOff() bool { return s.St.Setting(offOne+"jellyfin", "") != "" }

// jellyfinSet is the connection as it was filled in, also while it is switched off. Without one its base is "".
func (s *Server) jellyfinSet() jellySettings {
	if s.Cfg.JellyfinURL != "" {
		return jellySettings{base: s.Cfg.JellyfinURL, token: s.Cfg.JellyfinKey}
	}
	j, err := s.jellySettings()
	if err != nil || j.token == "" || s.validateOwnURL(j.base) != nil {
		return jellySettings{}
	}
	return j
}

// jellyfin is the one to talk to; its base is "" while there is none or it is switched off.
func (s *Server) jellyfin() jellySettings {
	if s.jellyfinOff() {
		return jellySettings{}
	}
	return s.jellyfinSet()
}

func (s *Server) getJellyfin(w http.ResponseWriter, r *http.Request) {
	j, err := s.jellySettings()
	if err != nil {
		jsonErr(w, 500, "Could not read settings")
		return
	}
	jsonOK(w, map[string]any{"url": j.base, "user": j.user, "on": j.token != "", "usesKey": j.token != "" && j.userID == "", "env": s.Cfg.JellyfinURL != "", "off": s.jellyfinOff()})
}

const jellyEnv = "Jellyfin is set through the server's environment variables; change it there"

func (s *Server) setJellyfin(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.JellyfinURL != "" {
		jsonErr(w, 409, jellyEnv)
		return
	}
	var in struct{ URL, User, Password, APIKey string }
	if !decode(w, r, &in) {
		return
	}
	j := jellySettings{base: strings.TrimRight(strings.TrimSpace(in.URL), "/"), token: strings.TrimSpace(in.APIKey)}
	in.User = strings.TrimSpace(in.User)
	if err := s.validateOwnURL(j.base); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	var err error
	failure := "Jellyfin does not accept this API key"
	switch {
	case j.token != "" && (in.User != "" || in.Password != ""):
		jsonErr(w, 400, "Choose one sign-in method")
		return
	case j.token != "":
		_, err = s.jellySearch(r.Context(), j, "MusicAlbum", "", 1) // the same question as later on, so a key that passes also works
	case in.User == "" || in.Password == "":
		jsonErr(w, 400, "Enter a username and password")
		return
	default:
		failure = "Wrong username or password"
		j, err = s.jellyLogin(r.Context(), j.base, in.User, in.Password)
	}
	switch {
	case errors.Is(err, errHTTPS):
		jsonErr(w, 400, errHTTPS.Error())
		return
	case errors.Is(err, errJellyLogin):
		jsonErr(w, 400, failure)
		return
	case err != nil:
		jsonErr(w, 400, "Jellyfin cannot be reached at this address")
		return
	}
	old, _ := s.jellySettings()
	if s.jellyfinSet().base == "" { // a new connection starts switched on
		_ = s.St.DeleteSetting(offOne + "jellyfin")
	}
	if err := s.saveJellySettings(j); err != nil {
		s.jellyLogout(r.Context(), j)
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.jellyLogout(r.Context(), old)
	s.St.ClearTries() // Jellyfin may have the pictures that were not found before
	s.kickArt()
	jsonOK(w, map[string]any{"ok": true})
}

// clearJellyfin forgets the connection. revoked is false when Jellyfin did not confirm that the login is gone there too.
func (s *Server) clearJellyfin(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.JellyfinURL != "" {
		jsonErr(w, 409, jellyEnv)
		return
	}
	j, err := s.jellySettings()
	if err == nil {
		err = s.saveJellySettings(jellySettings{})
	}
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true, "revoked": s.jellyLogout(r.Context(), j)})
}

// errJellyLogin: Jellyfin answered, but does not accept the login.
var errJellyLogin = errors.New("Jellyfin refused the login")

// jellyDo sends a request and returns the answer. The login travels in a header, so it is never part of an address.
func (s *Server) jellyDo(ctx context.Context, j jellySettings, method, path string, q url.Values, auth string, body any) ([]byte, error) {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		send = bytes.NewReader(b)
	}
	u := j.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, send)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "MediaBrowser "+auth)
	req.Header.Set("Accept", "application/json, image/jpeg, image/png")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.own.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, errJellyLogin
	case resp.StatusCode == http.StatusNotFound:
		return nil, errNoArt
	case resp.StatusCode/100 != 2:
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
}

func (j jellySettings) auth() string { return `Token="` + url.QueryEscape(j.token) + `"` }

// jellyLogin trades the password for a token with the rights of that user. The password is not kept.
// Every login is a device of its own: Jellyfin drops the earlier login of a user on the same device.
func (s *Server) jellyLogin(ctx context.Context, base, user, password string) (jellySettings, error) {
	raw, err := s.jellyDo(ctx, jellySettings{base: base}, http.MethodPost, "/Users/AuthenticateByName", nil,
		`Client="Playtrail", Device="Playtrail", DeviceId="playtrail-`+randToken(12)+`", Version="1"`,
		map[string]string{"Username": user, "Pw": password})
	if err != nil {
		return jellySettings{}, err
	}
	var out struct {
		AccessToken string
		User        struct{ ID, Name string }
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return jellySettings{}, err
	}
	if out.AccessToken == "" || out.User.ID == "" {
		return jellySettings{}, errors.New("no login in the answer")
	}
	return jellySettings{base: base, user: out.User.Name, userID: out.User.ID, token: out.AccessToken}, nil
}

// jellyLogout ends a login in Jellyfin itself. An API key was made there by hand, so that one stays.
// It reports false when the login may still be there.
func (s *Server) jellyLogout(ctx context.Context, j jellySettings) bool {
	if j.token == "" || j.userID == "" {
		return true
	}
	if s.validateOwnURL(j.base) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err := s.jellyDo(ctx, j, http.MethodPost, "/Sessions/Logout", nil, j.auth(), nil)
	if err != nil && !errors.Is(err, errJellyLogin) { // refused: it was gone already
		s.Log.Warn("ending the Jellyfin login failed", "err", err)
		return false
	}
	return true
}

type jellyItem struct {
	ID, Name, AlbumArtist, AlbumID, AlbumPrimaryImageTag string
	AlbumArtists                                         []struct{ Name string }
	Artists                                              []string
	ImageTags                                            map[string]string
}

// by is the album artist, all of them when there are more.
func (i jellyItem) by() string {
	var names []string
	for _, a := range i.AlbumArtists {
		names = append(names, a.Name)
	}
	if len(names) == 0 {
		return i.AlbumArtist
	}
	return strings.Join(names, ", ")
}

func (s *Server) jellySearch(ctx context.Context, j jellySettings, kind, name string, limit int) ([]jellyItem, error) {
	q := url.Values{"includeItemTypes": {kind}, "recursive": {"true"}, "limit": {fmt.Sprint(limit)}, "enableUserData": {"false"}, "enableTotalRecordCount": {"false"}, "enableImageTypes": {"Primary"}}
	if name != "" {
		q.Set("searchTerm", name)
	}
	if j.userID != "" {
		q.Set("userId", j.userID)
	}
	raw, err := s.jellyDo(ctx, j, http.MethodGet, "/Items", q, j.auth(), nil)
	if err != nil {
		return nil, err
	}
	var out struct{ Items *[]jellyItem }
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		return nil, errors.New("this is not an answer from Jellyfin")
	}
	return *out.Items, nil
}

// jellyLibrary lets the picture fetcher ask Jellyfin for album covers.
type jellyLibrary struct{ s *Server }

func (l jellyLibrary) ID() string { return "jellyfin" }

func (l jellyLibrary) Connected() bool { return l.s.jellyfin().base != "" }

func (l jellyLibrary) Cover(ctx context.Context, m store.Missing) (raw []byte, id string, err error) {
	j := l.s.jellyfin()
	if j.base == "" {
		return nil, "", nil
	}
	kind := "MusicAlbum"
	if m.Loose { // a track without an album: m.Name is the title of the track
		kind = "Audio"
	}
	// Jellyfin looks for this text anywhere in a name, so the short title also finds "Record (Deluxe Edition)".
	found, err := l.s.jellySearch(ctx, j, kind, artwork.Bare(m.Name), 100)
	if err != nil {
		return nil, "", err
	}
	if id = jellyCoverID(m, found); id == "" {
		return nil, "", nil
	}
	raw, err = l.s.jellyDo(ctx, j, http.MethodGet, "/Items/"+url.PathEscape(id)+"/Images/Primary",
		url.Values{"format": {"Jpg"}, "maxWidth": {"600"}, "maxHeight": {"600"}}, j.auth(), nil) // Playtrail cannot read WebP
	if errors.Is(err, errNoArt) {
		return nil, "", nil
	}
	return raw, id, err
}

// jellyCoverID picks the item whose picture is the cover of album m: by album artist, or else by the artists on it
// (a compilation has another album artist), but then only when just one album fits.
func jellyCoverID(m store.Missing, found []jellyItem) string {
	cover := func(i jellyItem) string {
		switch {
		case m.Loose && i.AlbumPrimaryImageTag != "" && i.AlbumID != "":
			return i.AlbumID
		case i.ImageTags["Primary"] != "":
			return i.ID
		}
		return ""
	}
	artists := func(i jellyItem) string { return strings.Join(i.Artists, ", ") }
	first, second := jellyItem.by, artists
	if m.Loose { // of a track its own artists say more
		first, second = artists, jellyItem.by
	}
	for _, i := range artwork.Match(m, len(found), func(i int) (string, string) { return found[i].Name, first(found[i]) }) {
		if first(found[i]) == "" { // Match has no objection to an unknown artist, but a title alone says too little
			continue
		}
		if id := cover(found[i]); id != "" {
			return id
		}
	}
	hits := artwork.Match(m, len(found), func(i int) (string, string) {
		one := func(int) (string, string) { return found[i].Name, second(found[i]) }
		if second(found[i]) == "" || len(artwork.Match(m, 1, one)) == 0 {
			return "", ""
		}
		return found[i].Name, m.Artist // so one with fewer other artists does not go before the rest
	})
	if len(hits) == 0 || len(hits) > 1 && !m.Loose {
		return ""
	}
	return cover(found[hits[0]])
}
