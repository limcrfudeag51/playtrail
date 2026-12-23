package server

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Single sign-on: logging in through the owner's own login service (OpenID Connect: Pocket ID, Authentik, Authelia, ...).
//
// Everyone links their own account first, in Settings → Account and with their password. An account is never picked by a
// name or e-mail address from the login service, because someone else could take that name there. What is kept is the
// service's own permanent number for the person (issuer and subject). It lives next to the passwords in the main user's
// database, under the same name ("" is the main user), and never in a backup.
//
// Passwords keep working, so nobody is locked out while the login service is down. The code of two-step login is not
// asked: the login service decides how someone proves who they are. That is why linking does ask for it.

// OIDCConfig is the login service from the environment. Issuer "" means there is none.
type OIDCConfig struct {
	Issuer, ClientID, ClientSecret string
	Name                           string // on the button
}

const (
	oidcCookie   = "playtrail_oidc"
	oidcPath     = "/api/v1/oidc"
	oidcCallback = oidcPath + "/callback" // under /api/, so the service worker keeps away from it
	oidcWait     = 10 * time.Minute       // how long someone may take at the login service
	oidcMaxTrips = 1000
)

// oidcTrip is one visit to the login service that did not come back yet.
type oidcTrip struct {
	browser         string // hash of the cookie: only the browser that left may come back
	nonce, verifier string
	callback        string
	back            string // the page to return to
	link            bool   // link an account, instead of logging in
	account         string // whose
	session         string // and from which login that was asked
	expires         time.Time
}

type oidcLogin struct {
	cfg      OIDCConfig
	http     *http.Client // like Navidrome's not behind the egress gate: the owner's own service, contacted only for a login
	limit    *limiter
	mu       sync.Mutex
	provider *oidc.Provider
	trips    map[string]oidcTrip // by hash of the state
}

func newOIDC(cfg OIDCConfig) *oidcLogin {
	if cfg.Issuer == "" {
		return nil
	}
	return &oidcLogin{cfg: cfg, http: &http.Client{Timeout: 10 * time.Second}, trips: map[string]oidcTrip{},
		limit: &limiter{hits: map[string][]time.Time{}, max: 20}}
}

// oidc is the login service of this server, nil without one.
func (s *Server) oidc() *oidcLogin {
	if s.hub == nil {
		return nil
	}
	return s.hub.oidc
}

func (s *Server) oidcName() string {
	if o := s.oidc(); o != nil {
		return o.cfg.Name
	}
	return ""
}

// discover asks the login service for its addresses, the first time someone uses it: Playtrail starts without it.
// shortcut: kept until a restart, ask again now and then if services turn out to move their addresses.
func (o *oidcLogin) discover(ctx context.Context) (*oidc.Provider, error) {
	o.mu.Lock()
	p := o.provider
	o.mu.Unlock()
	if p != nil {
		return p, nil
	}
	p, err := oidc.NewProvider(ctx, o.cfg.Issuer)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	o.provider = p
	o.mu.Unlock()
	return p, nil
}

func (o *oidcLogin) oauth(p *oidc.Provider, callback string) *oauth2.Config {
	ep := p.Endpoint()
	if o.cfg.ClientSecret == "" { // a public client: there is nothing to put in a header
		ep.AuthStyle = oauth2.AuthStyleInParams
	}
	return &oauth2.Config{ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, Endpoint: ep, RedirectURL: callback, Scopes: []string{oidc.ScopeOpenID, "profile"}}
}

func (o *oidcLogin) keep(state string, t oidcTrip) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	for k, x := range o.trips {
		if now.After(x.expires) {
			delete(o.trips, k)
		}
	}
	if len(o.trips) >= oidcMaxTrips {
		return false
	}
	o.trips[hashToken(state)] = t
	return true
}

// take returns a trip once.
func (o *oidcLogin) take(state string) (oidcTrip, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	t, ok := o.trips[hashToken(state)]
	delete(o.trips, hashToken(state))
	return t, ok && time.Now().Before(t.expires)
}

// ownAddress is the address the browser uses for this server. The browser says it itself (Origin), because behind a proxy
// Playtrail often does not know it is on https. The login service only returns to the addresses its owner allowed.
func (s *Server) ownAddress(r *http.Request) string {
	if u, err := url.Parse(r.Header.Get("Origin")); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	if s.cookieSecure(r) {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// leave answers with the address at the login service where the browser has to go.
func (s *Server) leave(w http.ResponseWriter, r *http.Request, t oidcTrip) {
	o := s.oidc()
	p, err := o.discover(oidc.ClientContext(r.Context(), o.http))
	if err != nil {
		s.Log.Error("single sign-on: the login service does not answer as expected", "err", cut(err.Error(), 300))
		jsonErr(w, 502, "The login service cannot be reached. Use your password for now")
		return
	}
	state, browser := randToken(32), randToken(32)
	t.browser, t.nonce, t.verifier = hashToken(browser), randToken(32), oauth2.GenerateVerifier()
	t.callback, t.expires = s.ownAddress(r)+oidcCallback, time.Now().Add(oidcWait)
	if !o.keep(state, t) {
		jsonErr(w, 429, "Too many attempts, try again in a minute")
		return
	}
	c := s.sessionCookie(r) // SameSite=Lax: it comes along when the login service sends the browser back
	c.Name, c.Path, c.Value, c.MaxAge = oidcCookie, oidcPath, browser, int(oidcWait.Seconds())
	http.SetCookie(w, c)
	jsonOK(w, map[string]any{"url": o.oauth(p, t.callback).AuthCodeURL(state, oidc.Nonce(t.nonce), oauth2.S256ChallengeOption(t.verifier))})
}

func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Playtrail") == "" {
		jsonErr(w, 403, "Invalid request")
		return
	}
	o := s.oidc()
	if o == nil {
		jsonErr(w, 404, "Not found")
		return
	}
	if !o.limit.allow(s.clientIP(r)) {
		jsonErr(w, 429, "Too many attempts, try again in a minute")
		return
	}
	var in struct{ Back string }
	if !decode(w, r, &in) {
		return
	}
	if !strings.HasPrefix(in.Back, "/") || !isKnownSPARoute(in.Back[1:]) { // only ever a page of Playtrail itself
		in.Back = "/"
	}
	s.leave(w, r, oidcTrip{back: in.Back})
}

// oidcLink starts linking. It asks for the password (and the code), because from then on the link gets around both.
func (s *Server) oidcLink(w http.ResponseWriter, r *http.Request) {
	if s.oidc() == nil {
		jsonErr(w, 404, "Not found")
		return
	}
	var in struct{ Password, Code string }
	if !decode(w, r, &in) {
		return
	}
	on, err := s.hub.twoFactorOn(s.account())
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	if !s.confirmed(w, r, in.Password, in.Code, on) {
		return
	}
	s.leave(w, r, oidcTrip{back: "/settings", link: true, account: s.account(), session: sessionID(r)})
}

// oidcReturn is where the login service sends the browser back to. It always ends on a page of Playtrail; ?sso= says how it went.
func (s *Server) oidcReturn(w http.ResponseWriter, r *http.Request) {
	o := s.oidc()
	if o == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	gone := s.sessionCookie(r)
	gone.Name, gone.Path, gone.MaxAge = oidcCookie, oidcPath, -1
	http.SetCookie(w, gone)
	t, ok := o.take(r.FormValue("state"))
	c, err := r.Cookie(oidcCookie)
	if !ok || err != nil || subtle.ConstantTimeCompare([]byte(hashToken(c.Value)), []byte(t.browser)) != 1 {
		http.Redirect(w, r, "/?sso=late", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, t.back+"?sso="+s.oidcFinish(w, r, o, t), http.StatusSeeOther)
}

func (s *Server) oidcFinish(w http.ResponseWriter, r *http.Request, o *oidcLogin, t oidcTrip) string {
	if e := r.FormValue("error"); e != "" {
		if e == "access_denied" {
			return "denied"
		}
		s.Log.Warn("single sign-on: the login service refused", "error", cut(e, 100), "why", cut(r.FormValue("error_description"), 300))
		return "failed"
	}
	id, label, err := o.whoCameBack(oidc.ClientContext(r.Context(), o.http), t, r.FormValue("code"))
	if err != nil {
		s.Log.Error("single sign-on failed", "err", cut(err.Error(), 300))
		return "failed"
	}
	db := s.hub.main.srv.St.DB
	if t.link {
		if !s.authed(r) || sessionID(r) != t.session || s.account() != t.account {
			return "late" // logged out, or someone else logged in meanwhile
		}
		var owner string
		err := db.QueryRow(`SELECT name FROM oidc_links WHERE issuer=? AND subject=?`, id.Issuer, id.Subject).Scan(&owner)
		if err == nil && owner != t.account {
			return "taken"
		}
		var n int64
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			var res sql.Result
			// only while the account exists: whoever gets the name of a removed one later would have this link
			if res, err = db.Exec(`INSERT INTO oidc_links(name,issuer,subject,label) SELECT name,?,?,? FROM users WHERE name=?
				ON CONFLICT(name) DO UPDATE SET issuer=excluded.issuer, subject=excluded.subject, label=excluded.label`, id.Issuer, id.Subject, label, t.account); err == nil {
				n, err = res.RowsAffected()
			}
		}
		if err != nil {
			s.Log.Error("single sign-on: linking", "err", err)
			return "failed"
		}
		if n == 0 {
			return "late"
		}
		return "linked"
	}
	var name string
	err = db.QueryRow(`SELECT name FROM oidc_links WHERE issuer=? AND subject=?`, id.Issuer, id.Subject).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "unknown"
	}
	who := s.hub.byAccount(name)
	if err == nil && who == nil {
		err = errors.New("the linked account is gone")
	}
	if err == nil {
		err = who.startSession(w, r)
	}
	if err != nil {
		s.Log.Error("single sign-on: logging in", "err", err)
		return "failed"
	}
	return "ok"
}

// whoCameBack exchanges the code for the signed statement of who this is, and checks that it was made for this visit.
func (o *oidcLogin) whoCameBack(ctx context.Context, t oidcTrip, code string) (*oidc.IDToken, string, error) {
	p, err := o.discover(ctx)
	if err != nil {
		return nil, "", err
	}
	tok, err := o.oauth(p, t.callback).Exchange(ctx, code, oauth2.VerifierOption(t.verifier))
	if err != nil {
		return nil, "", err
	}
	raw, _ := tok.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, "", err
	}
	if id.Subject == "" || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(t.nonce)) != 1 {
		return nil, "", errors.New("the answer belongs to another login")
	}
	var c struct {
		User string `json:"preferred_username"`
		Name string `json:"name"`
	}
	_ = id.Claims(&c) // only to show; not every service sends it
	if c.User == "" {
		c.User = c.Name
	}
	return id, cut(c.User, 100), nil
}

func (s *Server) getOIDC(w http.ResponseWriter, _ *http.Request) {
	o := s.oidc()
	if o == nil {
		jsonOK(w, map[string]any{"name": ""})
		return
	}
	label := ""
	err := s.hub.main.srv.St.DB.QueryRow(`SELECT label FROM oidc_links WHERE name=? AND issuer=?`, s.account(), o.cfg.Issuer).Scan(&label)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, map[string]any{"name": o.cfg.Name, "linked": err == nil, "label": label})
}

func (s *Server) oidcUnlink(w http.ResponseWriter, _ *http.Request) {
	if s.hub == nil {
		jsonErr(w, 404, "Not found")
		return
	}
	if err := s.hub.dropLink(s.account()); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// dropLink forgets which login belongs to an account: unlinked, removed, or its password was reset.
func (h *Hub) dropLink(name string) error {
	_, err := h.main.srv.St.DB.Exec(`DELETE FROM oidc_links WHERE name=?`, name)
	return err
}

// byAccount finds a user by the name their password is kept under.
func (h *Hub) byAccount(name string) *Server {
	if name == "" {
		return h.main.srv
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if m := h.users[name]; m != nil {
		return m.srv
	}
	return nil
}

// cut keeps the first n characters.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
