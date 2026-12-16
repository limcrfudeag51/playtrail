package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const cookieName = "playtrail_session"

func hashToken(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }

func randToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no entropy: cannot safely continue
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// limiter allows `max` attempts per minute per key (login brute-force protection).
type limiter struct {
	mu        sync.Mutex
	hits      map[string][]time.Time
	max       int
	lastSweep time.Time
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.lastSweep.IsZero() || now.Sub(l.lastSweep) > 2*time.Minute || len(l.hits) > 1000 {
		for k, times := range l.hits {
			kept := times[:0]
			for _, t := range times {
				if now.Sub(t) < time.Minute {
					kept = append(kept, t)
				}
			}
			if len(kept) == 0 {
				delete(l.hits, k)
			} else {
				l.hits[k] = kept
			}
		}
		l.lastSweep = now
	}
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

func remoteIP(r *http.Request) net.IP {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	return net.ParseIP(strings.TrimSpace(h))
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedProxy(r *http.Request) bool {
	return len(s.Cfg.TrustedProxies) > 0 && ipInNets(remoteIP(r), s.Cfg.TrustedProxies)
}

func (s *Server) clientIP(r *http.Request) string {
	rip := remoteIP(r)
	if ipInNets(rip, s.Cfg.TrustedProxies) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil && !ipInNets(ip, s.Cfg.TrustedProxies) {
					return ip.String()
				}
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
	}
	if rip != nil {
		return rip.String()
	}
	return r.RemoteAddr
}

func (s *Server) cookieSecure(r *http.Request) bool {
	return s.Cfg.Secure || r.TLS != nil || (s.isTrustedProxy(r) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https"))
}

// Keep login and logout consistent, including installations served over local HTTP.
func (s *Server) sessionCookie(r *http.Request) *http.Cookie {
	return &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cookieSecure(r)}
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return false
	}
	var exp int64
	if s.St.DB.QueryRow(`SELECT expires FROM sessions WHERE id=?`, hashToken(c.Value)).Scan(&exp) != nil {
		return false
	}
	return exp > time.Now().Unix()
}

var runtimePWKey = func() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}()

func hmacPassword(pw string) []byte {
	m := hmac.New(sha256.New, runtimePWKey)
	m.Write([]byte(pw))
	return m.Sum(nil)
}

func (s *Server) mainPasswordOK(pw string) bool {
	got, want := hmacPassword(pw), hmacPassword(s.Cfg.Password)
	return s.Cfg.Password != "" && subtle.ConstantTimeCompare(got, want) == 1
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Playtrail") == "" {
		jsonErr(w, 403, "Invalid request")
		return
	}
	if !s.loginLimit.allow(s.clientIP(r)) {
		s.Log.Warn("login rate limited", "ip", s.clientIP(r))
		jsonErr(w, 429, "Too many attempts, try again in a minute")
		return
	}
	var in struct{ Username, Password string }
	if !decode(w, r, &in) {
		return
	}
	who, ok, wrong := s, false, "Wrong password"
	if s.hub == nil {
		ok = s.mainPasswordOK(in.Password)
	} else {
		who = s.hub.byName(in.Username)
		ok = s.hub.passwordOK(who, in.Password)
		if s.hub.multi() {
			wrong = "Wrong username or password"
		}
	}
	if !ok {
		s.Log.Warn("failed login", "ip", s.clientIP(r))
		jsonErr(w, 401, wrong)
		return
	}
	tok := randToken(32)
	exp := time.Now().Add(30 * 24 * time.Hour)
	if _, err := who.St.DB.Exec(`INSERT INTO sessions(id,expires) VALUES(?,?)`, hashToken(tok), exp.Unix()); err != nil {
		jsonErr(w, 500, "Login failed")
		return
	}
	cookie := s.sessionCookie(r)
	cookie.Value, cookie.Expires = tok, exp
	http.SetCookie(w, cookie)
	who.St.DB.Exec(`DELETE FROM sessions WHERE expires<?`, time.Now().Unix())
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Playtrail") == "" {
		jsonErr(w, 403, "Invalid request")
		return
	}
	if c, err := r.Cookie(cookieName); err == nil {
		s.St.DB.Exec(`DELETE FROM sessions WHERE id=?`, hashToken(c.Value))
	}
	w.Header().Set("Clear-Site-Data", `"cache"`)
	cookie := s.sessionCookie(r)
	cookie.MaxAge = -1
	http.SetCookie(w, cookie)
	jsonOK(w, map[string]any{"ok": true})
}

// requireLogin protects an endpoint. Writes additionally need the X-Playtrail header (CSRF guard).
func (s *Server) requireLogin(h http.HandlerFunc, write bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authed(r) {
			jsonErr(w, 401, "Not logged in")
			return
		}
		if write && r.Header.Get("X-Playtrail") == "" {
			jsonErr(w, 403, "Invalid request")
			return
		}
		h(w, r)
	}
}

// readable lets public reads through unless the login gate is on.
func (s *Server) readable(h http.HandlerFunc) http.HandlerFunc {
	if !s.Cfg.LoginGate {
		return h
	}
	return s.requireLogin(h, false)
}

// bearer is the key in an `Authorization: Token <key>` header, or "".
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	for _, p := range []string{"Token ", "token ", "Bearer "} {
		if strings.HasPrefix(h, p) {
			return strings.TrimSpace(h[len(p):])
		}
	}
	return ""
}

// tokenAuth checks the API key of a request against stored token hashes.
func (s *Server) tokenAuth(r *http.Request) bool {
	t := bearer(r)
	if t == "" {
		return false
	}
	res, err := s.St.DB.Exec(`UPDATE tokens SET last_used=? WHERE hash=?`, time.Now().Unix(), hashToken(t))
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

// tokenLabel is the name given to the API key in the request (e.g. "Sonora"); empty if unknown.
func (s *Server) tokenLabel(r *http.Request) string {
	var l string
	if t := bearer(r); t != "" {
		_ = s.St.DB.QueryRow(`SELECT label FROM tokens WHERE hash=?`, hashToken(t)).Scan(&l)
	}
	return l
}
