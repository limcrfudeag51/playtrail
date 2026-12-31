package server

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"golang.org/x/oauth2"

	"playtrail/internal/store"
)

// loginService is a small stand-in for Pocket ID and the like, with really signed tokens.
type loginService struct {
	*httptest.Server
	key    crypto.PrivateKey
	down   bool
	codes  map[string]url.Values                         // code → what the browser came with
	who    map[string]string                             // code → subject
	change func(claims map[string]any)                   // spoils the token
	sign   func(key crypto.PrivateKey) crypto.PrivateKey // with another key
}

func newLoginService(t *testing.T) *loginService {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &loginService{key: key, codes: map[string]url.Values{}, who: map[string]string{}}
	std := &oidctest.Server{Algorithms: []string{oidc.ES256}, PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: oidc.ES256}}}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.down {
			http.Error(w, "down", 503)
			return
		}
		if r.URL.Path != "/token" {
			std.ServeHTTP(w, r)
			return
		}
		code := r.PostFormValue("code")
		q, ok := p.codes[code]
		delete(p.codes, code)
		id, secret, basic := r.BasicAuth()
		if !ok || !basic || id != "playtrail" || secret != "client-secret" || r.PostFormValue("redirect_uri") != q.Get("redirect_uri") ||
			q.Get("code_challenge_method") != "S256" || oauth2.S256ChallengeFromVerifier(r.PostFormValue("code_verifier")) != q.Get("code_challenge") {
			http.Error(w, `{"error":"invalid_grant"}`, 400)
			return
		}
		claims := map[string]any{"iss": p.URL, "aud": "playtrail", "sub": p.who[code], "nonce": q.Get("nonce"),
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "preferred_username": "name-of-" + p.who[code]}
		if p.change != nil {
			p.change(claims)
		}
		k := p.key
		if p.sign != nil {
			k = p.sign(k)
		}
		b, _ := json.Marshal(claims)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "x", "token_type": "Bearer", "id_token": oidctest.SignIDToken(k, "k", oidc.ES256, string(b))})
	}))
	std.SetIssuer(p.URL)
	t.Cleanup(p.Close)
	return p
}

// login pretends that subject logs in at the service: it returns the address the browser is sent back to.
func (p *loginService) login(t *testing.T, leave, subject string) string {
	t.Helper()
	u, err := url.Parse(leave)
	if err != nil || !strings.HasPrefix(leave, p.URL+"/auth?") {
		t.Fatalf("sent to %q", leave)
	}
	q, code := u.Query(), randToken(8)
	p.codes[code], p.who[code] = q, subject
	back, _ := url.Parse(q.Get("redirect_uri"))
	return back.Path + "?" + url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
}

// browser keeps its cookies.
type browser struct {
	h   http.Handler
	jar map[string]string
}

func (b *browser) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if method != "GET" { // a page that comes back from the login service cannot send this
		r.Header.Set("X-Playtrail", "1")
		r.Header.Set("Origin", "https://music.example")
	}
	for k, v := range b.jar {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.jar, c.Name)
		} else {
			b.jar[c.Name] = c.Value
		}
	}
	return w
}

func (b *browser) leave(t *testing.T, path, body string) string {
	t.Helper()
	w := b.do("POST", path, body)
	var out struct{ URL string }
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || out.URL == "" {
		t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return out.URL
}

func (b *browser) land(path string) string { return b.do("GET", path, "").Header().Get("Location") }
func (b *browser) user() string {
	var me struct {
		Authed   bool
		Username string
	}
	json.Unmarshal(b.do("GET", "/api/v1/me", "").Body.Bytes(), &me)
	if !me.Authed {
		return "nobody"
	}
	return me.Username
}

func ssoHub(t *testing.T, dir string, p *loginService) *Hub {
	h := newHub(t, dir)
	h.oidc = newOIDC(OIDCConfig{Issuer: p.URL, ClientID: "playtrail", ClientSecret: "client-secret", Name: "Pocket ID"})
	h.oidc.limit.max = 1000
	return h
}

func TestSingleSignOn(t *testing.T) {
	t.Parallel()
	p, dir := newLoginService(t), t.TempDir()
	h := ssoHub(t, dir, p)
	defer func() { h.Close() }()
	open := func() *browser { return &browser{h, map[string]string{}} }
	want := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %q, want %q", what, got, want)
		}
	}
	sso := func(b *browser, subject string) string {
		t.Helper()
		return b.land(p.login(t, b.leave(t, "/api/v1/oidc/start", `{"back":"/year/2025"}`), subject))
	}
	link := func(b *browser, pw, subject string) string {
		t.Helper()
		return b.land(p.login(t, b.leave(t, "/api/v1/oidc/link", `{"password":"`+pw+`"}`), subject))
	}
	admin, anna := open(), open()
	admin.do("POST", "/api/v1/login", `{"password":"main-password"}`)
	main := admin.user()
	for _, n := range []string{"anna", "bob"} {
		admin.do("POST", "/api/v1/users", `{"name":"`+n+`","password":"`+n+`-password"}`)
	}
	anna.do("POST", "/api/v1/login", `{"username":"anna","password":"anna-password"}`)

	// nobody gets in, or an account, by having a login at the service: also not with the name of a user here
	stranger := open()
	want("not linked", sso(stranger, "anna"), "/year/2025?sso=unknown")
	want("not linked", stranger.user(), "nobody")

	if c := anna.do("POST", "/api/v1/oidc/link", `{"password":"nope"}`).Code; c != 403 {
		t.Fatalf("linking without the password: %d", c)
	}
	if c := open().do("POST", "/api/v1/oidc/link", `{"password":"main-password"}`).Code; c != 401 {
		t.Fatalf("linking without a login: %d", c)
	}
	want("link", link(anna, "anna-password", "sub-a"), "/settings?sso=linked")
	h.main.srv.St.DB.Exec(`UPDATE oidc_links SET issuer='https://old.example' WHERE name='anna'`) // the server moved to another service
	if b := anna.do("GET", "/api/v1/oidc", "").Body.String(); !strings.Contains(b, `"linked":false`) {
		t.Fatalf("a link with the old service: %s", b)
	}
	want("link again", link(anna, "anna-password", "sub-a"), "/settings?sso=linked")
	want("taken", link(admin, "main-password", "sub-a"), "/settings?sso=taken")
	want("link the main user", link(admin, "main-password", "sub-m"), "/settings?sso=linked")
	if b := anna.do("GET", "/api/v1/oidc", "").Body.String(); !strings.Contains(b, `"label":"name-of-sub-a"`) || !strings.Contains(b, `"linked":true`) {
		t.Fatalf("status: %s", b)
	}
	for subject, user := range map[string]string{"sub-a": "anna", "sub-m": main} {
		b := open()
		want("log in", sso(b, subject), "/year/2025?sso=ok")
		want("logged in as", b.user(), user)
	}

	// a login that somebody else started, that was used before, or that took too long
	b := open()
	back := p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-a")
	other := open()
	want("another browser", other.land(back), "/?sso=late")
	want("another browser", other.user(), "nobody")
	back = p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-a")
	other.leave(t, "/api/v1/oidc/start", `{}`) // busy with a login of its own
	want("another browser", other.land(back), "/?sso=late")
	want("another browser", other.user(), "nobody")
	back = p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-a")
	want("the same browser", b.land(back), "/?sso=ok")
	b.do("POST", "/api/v1/logout", `{}`)
	want("used state", b.land(back), "/?sso=late")
	want("no state", b.land(oidcCallback+"?code=x"), "/?sso=late")
	back = p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-a")
	for k, x := range h.oidc.trips {
		x.expires = time.Now().Add(-time.Second)
		h.oidc.trips[k] = x
	}
	want("too late", b.land(back), "/?sso=late")
	want("refused there", b.land(oidcCallback+"?error=access_denied&state="+url.QueryEscape(mustQuery(t, b.leave(t, "/api/v1/oidc/start", `{}`), "state"))), "/?sso=denied")

	// answers that do not hold
	for what, change := range map[string]func(map[string]any){
		"nonce":    func(c map[string]any) { c["nonce"] = "another" },
		"no nonce": func(c map[string]any) { delete(c, "nonce") },
		"audience": func(c map[string]any) { c["aud"] = "another-app" },
		"issuer":   func(c map[string]any) { c["iss"] = "https://elsewhere.example" },
		"expired":  func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
	} {
		p.change = change
		want(what, sso(b, "sub-a"), "/year/2025?sso=failed")
	}
	p.change = nil
	p.sign = func(crypto.PrivateKey) crypto.PrivateKey {
		k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		return k
	}
	want("signature", sso(b, "sub-a"), "/year/2025?sso=failed")
	p.sign = nil
	want("still nobody", b.user(), "nobody")

	// linking belongs to the login that asked for it
	bob := open()
	bob.do("POST", "/api/v1/login", `{"username":"bob","password":"bob-password"}`)
	back = p.login(t, bob.leave(t, "/api/v1/oidc/link", `{"password":"bob-password"}`), "sub-b")
	bob.do("POST", "/api/v1/logout", `{}`)
	bob.do("POST", "/api/v1/login", `{"username":"anna","password":"anna-password"}`)
	want("someone else logged in meanwhile", bob.land(back), "/settings?sso=late")
	want("not linked", sso(open(), "sub-b"), "/year/2025?sso=unknown")

	// only pages of Playtrail itself
	for _, evil := range []string{"//evil.example", "https://evil.example", `/\\evil.example`, "/artist/..//evil.example"} {
		b := open()
		want(evil, b.land(p.login(t, b.leave(t, "/api/v1/oidc/start", `{"back":"`+evil+`"}`), "sub-a")), "/?sso=ok")
	}

	// a backup has no links
	snap := filepath.Join(t.TempDir(), "snap.db")
	if _, err := h.main.srv.St.DB.Exec(`VACUUM INTO ?`, snap); err != nil {
		t.Fatal(err)
	}
	if err := scrubBackupDB(snap); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(snap)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n := -1
	if st.DB.QueryRow(`SELECT count(*) FROM oidc_links`).Scan(&n); n != 0 {
		t.Fatalf("links in a backup: %d", n)
	}

	// a removed user is out, and the next one with that name does not get the link
	admin.do("DELETE", "/api/v1/users/anna", "")
	want("removed", sso(open(), "sub-a"), "/year/2025?sso=unknown")
	admin.do("POST", "/api/v1/users", `{"name":"anna","password":"anna-password-2"}`)
	want("same name again", sso(open(), "sub-a"), "/year/2025?sso=unknown")

	// links survive a restart, but not a new password: that is how you lock everyone else out
	h.Close()
	h = ssoHub(t, dir, p)
	want("after a restart", sso(open(), "sub-m"), "/year/2025?sso=ok")
	h.main.srv.Cfg.Password = "another-password"
	if err := h.keepMainPassword(); err != nil {
		t.Fatal(err)
	}
	want("new main password", sso(open(), "sub-m"), "/year/2025?sso=unknown")
}

func mustQuery(t *testing.T, address, key string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get(key)
}

// The user's own password, or a new one from the main user, also ends the link; unlinking does so by hand.
func TestSingleSignOnUnlink(t *testing.T) {
	t.Parallel()
	p := newLoginService(t)
	h := ssoHub(t, t.TempDir(), p)
	defer h.Close()
	admin, anna := &browser{h, map[string]string{}}, &browser{h, map[string]string{}}
	admin.do("POST", "/api/v1/login", `{"password":"main-password"}`)
	admin.do("POST", "/api/v1/users", `{"name":"anna","password":"anna-password"}`)
	pw := "anna-password"
	for what, end := range map[string]func() int{
		"unlink": func() int { return anna.do("DELETE", "/api/v1/oidc/link", "").Code },
		"own password": func() int {
			old := pw
			pw += "1"
			return anna.do("POST", "/api/v1/password", `{"current":"`+old+`","password":"`+pw+`"}`).Code
		},
		"password from the main user": func() int {
			pw += "2"
			return admin.do("POST", "/api/v1/users/anna/password", `{"password":"`+pw+`"}`).Code
		},
	} {
		anna.do("POST", "/api/v1/login", `{"username":"anna","password":"`+pw+`"}`)
		if at := anna.land(p.login(t, anna.leave(t, "/api/v1/oidc/link", `{"password":"`+pw+`"}`), "sub-a")); at != "/settings?sso=linked" {
			t.Fatalf("%s: link: %s", what, at)
		}
		if c := end(); c != 200 {
			t.Fatalf("%s: %d", what, c)
		}
		b := &browser{h, map[string]string{}}
		if at := b.land(p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-a")); at != "/?sso=unknown" || b.user() != "nobody" {
			t.Fatalf("%s: still linked: %s", what, at)
		}
	}
}

// Two-step login: linking asks for the code, a linked login does not, and the password still does.
func TestSingleSignOnTwoStep(t *testing.T) {
	p := newLoginService(t)
	h := ssoHub(t, t.TempDir(), p)
	defer h.Close()
	b := &browser{h, map[string]string{}}
	b.do("POST", "/api/v1/login", `{"password":"main-password"}`)
	secret := []byte("12345678901234567890")
	h.main.srv.St.DB.Exec(`INSERT INTO twofactor(name,secret,active) VALUES('',?,1)`, b32.EncodeToString(secret))
	if c := b.do("POST", "/api/v1/oidc/link", `{"password":"main-password"}`).Code; c != 403 {
		t.Fatalf("linking without the code: %d", c)
	}
	code := totpAt(secret, totpNow())
	if at := b.land(p.login(t, b.leave(t, "/api/v1/oidc/link", `{"password":"main-password","code":"`+code+`"}`), "sub-m")); at != "/settings?sso=linked" {
		t.Fatalf("link: %s", at)
	}
	b = &browser{h, map[string]string{}}
	if at := b.land(p.login(t, b.leave(t, "/api/v1/oidc/start", `{}`), "sub-m")); at != "/?sso=ok" || b.user() == "nobody" {
		t.Fatalf("log in: %s", at)
	}
	if c := b.do("POST", "/api/v1/login", `{"password":"main-password"}`).Code; c != 401 {
		t.Fatalf("password without the code: %d", c)
	}
}

// Playtrail works without the login service, and notices by itself when it is back.
func TestSingleSignOnDown(t *testing.T) {
	t.Parallel()
	p := newLoginService(t)
	p.down = true
	h := ssoHub(t, t.TempDir(), p)
	defer h.Close()
	b := &browser{h, map[string]string{}}
	if w := b.do("POST", "/api/v1/oidc/start", `{}`); w.Code != 502 {
		t.Fatalf("down: %d %s", w.Code, w.Body)
	}
	if c := b.do("POST", "/api/v1/login", `{"password":"main-password"}`).Code; c != 200 {
		t.Fatalf("password while it is down: %d", c)
	}
	p.down = false
	to := b.leave(t, "/api/v1/oidc/start", `{}`)
	if got := mustQuery(t, to, "redirect_uri"); got != "https://music.example"+oidcCallback {
		t.Fatalf("comes back to %s", got)
	}

	// without the setting there is nothing to see or to use
	h.oidc = nil
	if w := b.do("POST", "/api/v1/oidc/start", `{}`); w.Code != 404 {
		t.Fatalf("not set up: %d", w.Code)
	}
	if s := b.do("GET", "/api/v1/me", "").Body.String(); !strings.Contains(s, `"sso":""`) {
		t.Fatalf("me: %s", s)
	}
}

func TestSingleSignOnConfig(t *testing.T) {
	t.Setenv("PLAYTRAIL_PASSWORD", "a-good-password")
	t.Setenv("PLAYTRAIL_OIDC_ISSUER", "https://login.example/application/o/playtrail/")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("an issuer without a client ID")
	}
	t.Setenv("PLAYTRAIL_OIDC_CLIENT_ID", "playtrail")
	c, err := LoadConfig()
	if err != nil || c.OIDC.Issuer != "https://login.example/application/o/playtrail/" || c.OIDC.Name != "SSO" { // the slash is part of the name
		t.Fatalf("%v %+v", err, c.OIDC)
	}
	t.Setenv("PLAYTRAIL_OIDC_ISSUER", "login.example")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("an issuer without https://")
	}
}
