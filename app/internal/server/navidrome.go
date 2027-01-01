package server

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/players"
	"playtrail/internal/store"
	"playtrail/internal/subsonic"
	"playtrail/internal/textnorm"
)

func (s *Server) isNavidromeIPAllowed(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.IsLoopback() {
		return s.Cfg.AllowLocalNavidrome
	}
	if ip.IsPrivate() {
		return s.Cfg.AllowPrivateNavidrome
	}
	return artwork.IsPublicIP(ip)
}

func (s *Server) validateNavidromeURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("The address must start with http:// or https://")
	}
	if u.User != nil {
		return errors.New("Username or password in the URL is not allowed")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return errors.New("Enter the Navidrome base address without a query or fragment")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		if !s.Cfg.AllowLocalNavidrome {
			return errors.New("Local addresses are turned off")
		}
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if !s.isNavidromeIPAllowed(ip) {
			return errors.New("This IP address is not allowed for Navidrome")
		}
		if u.Scheme == "http" && artwork.IsPublicIP(ip) {
			return errHTTPS
		}
	}
	return nil
}

var errHTTPS = errors.New("Use https:// for public Navidrome servers")

// plainHTTP marks the context of a request without https, so the dialer can refuse public addresses for it.
type plainHTTP struct{}

type markPlain struct{ next http.RoundTripper }

func (m markPlain) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "http" {
		r = r.WithContext(context.WithValue(r.Context(), plainHTTP{}, true))
	}
	return m.next.RoundTrip(r)
}

// checkedDial connects only to addresses that are allowed, and gives an answer this long to start.
func (s *Server) checkedDial(wait time.Duration) http.RoundTripper {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		ControlContext: func(ctx context.Context, network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if !s.isNavidromeIPAllowed(ip) {
				return errors.New("network address for Navidrome blocked")
			}
			if ctx.Value(plainHTTP{}) != nil && artwork.IsPublicIP(ip) {
				return errHTTPS
			}
			return nil
		},
	}
	return markPlain{&http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: wait,
	}}
}

func noRedirect(*http.Request, []*http.Request) error { return errors.New("redirects are not allowed") }

func (s *Server) subsonicClient() *http.Client {
	return &http.Client{Timeout: 8 * time.Second, Transport: s.checkedDial(5 * time.Second), CheckRedirect: noRedirect}
}

type navSettings struct {
	base, user, token, salt, key string
}

// Read a single snapshot so reconnecting cannot mix servers and credentials.
func (s *Server) navSettings() (navSettings, error) {
	var n navSettings
	err := s.St.DB.QueryRow(`SELECT
 COALESCE((SELECT v FROM settings WHERE k='subsonic_url'),''),
 COALESCE((SELECT v FROM settings WHERE k='subsonic_user'),''),
 COALESCE((SELECT v FROM settings WHERE k='subsonic_token'),''),
 COALESCE((SELECT v FROM settings WHERE k='subsonic_salt'),''),
 COALESCE((SELECT v FROM settings WHERE k='subsonic_api_key'),'')`).Scan(&n.base, &n.user, &n.token, &n.salt, &n.key)
	return n, err
}

func (s *Server) saveNavSettings(n navSettings) error {
	_, err := s.St.DB.Exec(`INSERT INTO settings(k,v) VALUES
 ('subsonic_url',?),('subsonic_user',?),('subsonic_token',?),('subsonic_salt',?),('subsonic_api_key',?)
 ON CONFLICT(k) DO UPDATE SET v=excluded.v`, n.base, n.user, n.token, n.salt, n.key)
	return err
}

// subsonic is the Navidrome to talk to, or "" while there is none or it is switched off.
func (s *Server) subsonic() (string, string) {
	if s.navidromeOff() {
		return "", ""
	}
	return s.navidromeSet()
}

// navidromeOff: switched off under Settings → Connections; the address and login stay.
func (s *Server) navidromeOff() bool { return s.St.Setting(offOne+"navidrome", "") != "" }

// navidromeSet is the connection as it was filled in, also while it is switched off.
func (s *Server) navidromeSet() (string, string) {
	if s.Cfg.SubsonicURL != "" {
		return s.Cfg.SubsonicURL, s.Cfg.SubsonicParams
	}
	n, err := s.navSettings()
	if err != nil || n.base == "" || n.user == "" || s.validateNavidromeURL(n.base) != nil {
		return "", ""
	}
	if n.key != "" {
		return n.base, url.Values{"apiKey": {n.key}, "u": {n.user}}.Encode()
	}
	if n.token == "" {
		return "", ""
	}
	return n.base, url.Values{"u": {n.user}, "t": {n.token}, "s": {n.salt}}.Encode()
}

func (s *Server) getNavidrome(w http.ResponseWriter, r *http.Request) {
	n, err := s.navSettings()
	if err != nil {
		jsonErr(w, 500, "Could not read settings")
		return
	}
	jsonOK(w, map[string]any{"url": n.base, "user": n.user, "on": n.key != "" || n.token != "", "usesKey": n.key != "", "env": s.Cfg.SubsonicURL != "", "off": s.navidromeOff()})
}

func (s *Server) setNavidrome(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.SubsonicURL != "" {
		jsonErr(w, 409, "Navidrome is set through the server's environment variables; change it there")
		return
	}
	var in struct{ URL, User, Password, APIKey string }
	if !decode(w, r, &in) {
		return
	}
	in.URL, in.User = strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.User)
	if err := s.validateNavidromeURL(in.URL); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	n := navSettings{base: in.URL, user: in.User, key: strings.TrimSpace(in.APIKey)}
	q := url.Values{"f": {"json"}, "v": {"1.13.0"}, "c": {"playtrail"}}
	endpoint := "ping"
	failure := "Wrong username or password"
	if n.key != "" {
		if in.Password != "" || in.User != "" {
			jsonErr(w, 400, "Choose one sign-in method")
			return
		}
		endpoint = "tokenInfo"
		failure = "Check your API key and make sure Navidrome supports API keys."
		q.Set("apiKey", n.key)
	} else {
		if n.user == "" || in.Password == "" {
			jsonErr(w, 400, "Enter a username and password")
			return
		}
		// Subsonic token authentication requires MD5. Only for legacy password connections.
		n.salt = randToken(6)
		sum := md5.Sum([]byte(in.Password + n.salt))
		n.token = hex.EncodeToString(sum[:])
		q.Set("u", n.user)
		q.Set("s", n.salt)
		q.Set("t", n.token)
	}
	req, err := subsonic.NewRequest(r.Context(), n.base+"/rest/"+endpoint, q.Encode())
	if err != nil {
		jsonErr(w, 400, "The address must start with http:// or https://")
		return
	}
	resp, err := s.nd.Do(req)
	if errors.Is(err, errHTTPS) {
		jsonErr(w, 400, errHTTPS.Error())
		return
	}
	if err != nil {
		jsonErr(w, 400, "Navidrome cannot be reached at this address")
		return
	}
	defer resp.Body.Close()
	var out struct {
		R struct {
			Status    string `json:"status"`
			TokenInfo struct {
				Username string `json:"username"`
			} `json:"tokenInfo"`
		} `json:"subsonic-response"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.R.Status != "ok" {
		jsonErr(w, 400, failure)
		return
	}
	if n.key != "" {
		n.user = strings.TrimSpace(out.R.TokenInfo.Username)
		if n.user == "" {
			jsonErr(w, 400, failure)
			return
		}
	}
	if base, _ := s.navidromeSet(); base == "" { // a new connection starts switched on
		_ = s.St.DeleteSetting(offOne + "navidrome")
	}
	if err := s.saveNavSettings(n); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.St.ClearTries() // Navidrome may have the pictures that were not found before
	s.kickArt()
	jsonOK(w, map[string]any{"ok": true})
}

// navidromeNow asks Navidrome right away what plays, which also shows whether the connection works.
func (s *Server) navidromeNow(w http.ResponseWriter, r *http.Request) {
	if base, _ := s.subsonic(); base == "" {
		jsonErr(w, 409, "Not connected")
		return
	}
	n, err := s.Players.Check(r.Context())
	if errors.Is(err, players.ErrLogin) {
		jsonErr(w, 502, "Navidrome does not accept this login anymore. Connect it again.")
		return
	}
	if err != nil {
		jsonErr(w, 502, "Navidrome cannot be reached at this address")
		return
	}
	jsonOK(w, map[string]any{"playing": n})
}

func (s *Server) clearNavidrome(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.SubsonicURL != "" {
		jsonErr(w, 409, "Navidrome is set through the server's environment variables; change it there")
		return
	}
	if err := s.saveNavSettings(navSettings{}); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// recordPlay stores a play seen in Navidrome's now-playing list. A listen that Navidrome or multi-scrobbler
// already sent within a minute counts as the same play.
func (s *Server) recordPlay(p players.Play) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	artists := p.Artists
	if len(artists) < 2 { // an older server, or a file tagged with one name
		artists = textnorm.SplitArtists(p.Artist)
	}
	l := store.Listen{Artists: artists, Exact: len(p.Artists) > 1, Track: p.Title, Album: p.Album, Client: p.Player, Duration: p.Duration, TS: p.Start.Unix()}
	if l.Client == "" {
		l.Client = "Navidrome"
	}
	ok, err := s.St.AddListenNear(l, dupWindow(l.Duration))
	s.Log.Info("scrobble", "client", l.Client, "track", l.Track, "type", "navidrome-poll", "added", ok, "err", err)
	if ok {
		s.Changed()
	}
	if err == nil {
		s.navidromeCoverLater(l, p.CoverArt)
	}
}

// SplitFeatArtists runs once: artists stored as "A feat. B" become A and B (the rule is remembered for later scrobbles).
func (s *Server) SplitFeatArtists() {
	if s.St.Setting("feat_split_v1", "") != "" {
		return
	}
	rows, err := s.St.DB.Query(`SELECT id,name FROM artists WHERE name LIKE '% feat%' OR name LIKE '% ft%' OR name LIKE '%;%'`)
	if err != nil {
		return
	}
	type art struct {
		id   int64
		name string
	}
	var found []art
	for rows.Next() {
		var a art
		if rows.Scan(&a.id, &a.name) == nil && len(textnorm.SplitArtists(a.name)) > 1 {
			found = append(found, a)
		}
	}
	rows.Close()
	for _, a := range found {
		if _, err := s.St.SplitArtist(a.id, textnorm.SplitArtists(a.name)); err != nil {
			s.Log.Warn("splitting artist failed", "name", a.name, "err", err)
		}
	}
	if len(found) > 0 {
		s.Log.Info("artists split", "count", len(found))
		s.Changed()
	}
	s.St.SetSetting("feat_split_v1", "1")
}
