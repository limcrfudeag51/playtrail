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

func (s *Server) subsonicClient() *http.Client {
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
	return &http.Client{
		Timeout: 8 * time.Second,
		Transport: markPlain{&http.Transport{
			DialContext:           dialer.DialContext,
			MaxIdleConns:          4,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 5 * time.Second,
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirects are not allowed for Navidrome")
		},
	}
}

// subsonic returns the Navidrome address and query parameters: environment first, then the settings page.
func (s *Server) subsonic() (string, string) {
	if s.Cfg.SubsonicURL != "" {
		return s.Cfg.SubsonicURL, s.Cfg.SubsonicParams
	}
	u, user, t, salt := s.St.Setting("subsonic_url", ""), s.St.Setting("subsonic_user", ""), s.St.Setting("subsonic_token", ""), s.St.Setting("subsonic_salt", "")
	if u == "" || user == "" || t == "" {
		return "", ""
	}
	return u, url.Values{"u": {user}, "t": {t}, "s": {salt}}.Encode()
}

func (s *Server) getNavidrome(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]any{"url": s.St.Setting("subsonic_url", ""), "user": s.St.Setting("subsonic_user", ""),
		"on": s.St.Setting("subsonic_token", "") != "", "env": s.Cfg.SubsonicURL != ""})
}

func (s *Server) setNavidrome(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.SubsonicURL != "" {
		jsonErr(w, 409, "Navidrome is set through the server's environment variables; change it there")
		return
	}
	var in struct{ URL, User, Password string }
	if !decode(w, r, &in) {
		return
	}
	in.URL, in.User = strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.User)
	if err := s.validateNavidromeURL(in.URL); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	if in.User == "" || in.Password == "" {
		jsonErr(w, 400, "Enter a username and password")
		return
	}
	// Only a token (md5 of password + salt) is stored, never the password itself.
	salt := randToken(6)
	sum := md5.Sum([]byte(in.Password + salt))
	token := hex.EncodeToString(sum[:])
	q := url.Values{"u": {in.User}, "t": {token}, "s": {salt}, "f": {"json"}, "v": {"1.13.0"}, "c": {"playtrail"}}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, in.URL+"/rest/ping?"+q.Encode(), nil)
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
			Status string `json:"status"`
		} `json:"subsonic-response"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out) != nil || out.R.Status != "ok" {
		jsonErr(w, 400, "Wrong username or password")
		return
	}
	for k, v := range map[string]string{"subsonic_url": in.URL, "subsonic_user": in.User, "subsonic_token": token, "subsonic_salt": salt} {
		if err := s.St.SetSetting(k, v); err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
	}
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) clearNavidrome(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.SubsonicURL != "" {
		jsonErr(w, 409, "Navidrome is set through the server's environment variables; change it there")
		return
	}
	for _, k := range []string{"subsonic_url", "subsonic_user", "subsonic_token", "subsonic_salt"} {
		s.St.SetSetting(k, "")
	}
	jsonOK(w, map[string]any{"ok": true})
}

// recordPlay stores a play seen in Navidrome's now-playing list. A listen that Navidrome or multi-scrobbler
// already sent within a minute counts as the same play.
func (s *Server) recordPlay(p players.Play) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	l := store.Listen{Artists: textnorm.SplitArtists(p.Artist), Track: p.Title, Album: p.Album, Client: p.Player, Duration: p.Duration, TS: p.Start.Unix()}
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
