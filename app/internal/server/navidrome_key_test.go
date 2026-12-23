package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

func TestNavidromeKeyLifecycle(t *testing.T) {
	const key = "fictional+key&1"
	img := tinyPNG(t)
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/music/rest/ping" && r.Method == "GET" && r.URL.Query().Get("u") == "old" {
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok"}}`)
			return
		}
		if r.Method != "POST" || r.URL.RawQuery != "" || r.ParseForm() != nil {
			t.Error("expected a form POST without query")
			http.Error(w, "bad request", 400)
			return
		}
		for _, param := range []string{"u", "t", "s", "p"} {
			if r.PostForm.Has(param) {
				t.Error("key and password fields must not mix")
			}
		}
		if r.PostForm.Get("apiKey") != key {
			fmt.Fprint(w, `{"subsonic-response":{"status":"failed"}}`)
			return
		}
		switch r.URL.Path {
		case "/music/rest/tokenInfo":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","tokenInfo":{"username":"demo"}}}`)
		case "/music/rest/getNowPlaying":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","nowPlaying":{"entry":[{"artist":"Band","title":"Tune","username":"demo","playerName":"Player A"},{"artist":"Band","title":"Other","username":"else","playerName":"Player B"}]}}}`)
		case "/music/rest/search3":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"artist":"Band","title":"Tune","coverArt":"cover-one"}]}}}`)
		case "/music/rest/getCoverArt":
			if r.PostForm.Get("id") != "cover-one" {
				t.Error("wrong cover")
			}
			w.Write(img)
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer nd.Close()
	e := newEnv(t)
	e.login()
	e.srv.Cfg.AllowLocalNavidrome = true
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	post := func(fields map[string]string, want int) {
		t.Helper()
		fields["url"] = nd.URL + "/music/"
		b, _ := json.Marshal(fields)
		rr := e.do("POST", "/api/v1/navidrome", strings.NewReader(string(b)), hdr)
		if rr.Code != want {
			t.Fatalf("connection status %d, want %d", rr.Code, want)
		}
	}
	old := map[string]string{"user": "old", "password": "fixture"}
	post(old, 200)
	_, original := e.srv.subsonic()
	post(map[string]string{"apiKey": "invalid"}, 400)
	if _, params := e.srv.subsonic(); params != original || original == "" {
		t.Fatal("failed switch changed existing settings")
	}
	post(map[string]string{"apiKey": key}, 200)
	state := e.do("GET", "/api/v1/navidrome", nil, nil)
	if state.Code != 200 || strings.Contains(state.Body.String(), "fictional") || !strings.Contains(state.Body.String(), `"usesKey":true`) || !strings.Contains(state.Body.String(), `"user":"demo"`) {
		t.Fatal("wrong public connection status")
	}
	if e.st.Setting("subsonic_token", "") != "" || e.st.Setting("subsonic_salt", "") != "" {
		t.Fatal("stale login")
	}
	if e.srv.Players.Player(t.Context(), "Band", "Tune") != "Player A" || e.srv.Players.Player(t.Context(), "Band", "Other") != "" {
		t.Fatal("incorrect player attribution")
	}
	if rr := e.do("POST", "/api/v1/navidrome/now", nil, hdr); rr.Code != 200 || !strings.Contains(rr.Body.String(), `"playing":1`) {
		t.Fatalf("check now: %d %s", rr.Code, rr.Body)
	}
	before, _ := e.srv.navSettings()
	setOut(t, e, "navidrome", false)
	if base, _ := e.srv.subsonic(); base != "" || e.srv.Players.Watching() || e.do("POST", "/api/v1/navidrome/now", nil, hdr).Code != 409 {
		t.Fatal("switched off, but still in use")
	}
	if kept, _ := e.srv.navSettings(); kept != before {
		t.Fatal("switching off must keep the login")
	}
	setOut(t, e, "navidrome", true)
	e.st.SetSetting("subsonic_api_key", "revoked")
	if rr := e.do("POST", "/api/v1/navidrome/now", nil, hdr); rr.Code != 502 || !strings.Contains(rr.Body.String(), "does not accept") {
		t.Fatalf("a refused key: %d %s", rr.Code, rr.Body)
	}
	e.st.SetSetting("subsonic_api_key", key)
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: t.TempDir()}
	l := store.Listen{Track: "Tune", Album: "Record", Artists: []string{"Band"}, TS: 100}
	if _, _, err := e.st.AddListen(l); err != nil {
		t.Fatal(err)
	}
	e.srv.navidromeCover(t.Context(), l, "")
	_, album, _, _, _ := e.st.FindNowPlaying(l)
	if e.st.Image("album", album) == "" {
		t.Fatal("missing cover")
	}
	post(old, 200)
	if e.st.Setting("subsonic_api_key", "") != "" {
		t.Fatal("old key retained")
	}
	post(map[string]string{"apiKey": key}, 200)
	if e.do("DELETE", "/api/v1/navidrome", nil, hdr).Code != 200 {
		t.Fatal("disconnect")
	}
	if n, err := e.srv.navSettings(); err != nil || n != (navSettings{}) {
		t.Fatal("disconnect did not clear settings")
	}
}

func TestSessionCookieTransports(t *testing.T) {
	for _, tc := range []struct {
		name, scheme                 string
		forced, proxy, trusted, want bool
	}{
		{"local HTTP", "http", false, false, false, false},
		{"HTTPS", "https", false, false, false, true},
		{"forced", "http", true, false, false, true},
		{"HTTPS proxy", "http", false, true, true, true},
		{"untrusted header", "http", false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.srv.Cfg.Secure = tc.forced
			if tc.trusted {
				e.srv.Cfg.TrustedProxies, _ = parseCIDRs("127.0.0.1/32")
			}
			for _, action := range []string{"login", "logout"} {
				req := httptest.NewRequest("POST", tc.scheme+"://localhost/api/v1/"+action, strings.NewReader(`{"password":"test-password"}`))
				req.RemoteAddr = "127.0.0.1:1234"
				req.Header.Set("X-Playtrail", "1")
				if tc.proxy {
					req.Header.Set("X-Forwarded-Proto", "https")
				}
				if e.jar != nil {
					req.AddCookie(e.jar)
				}
				rr := httptest.NewRecorder()
				e.h.ServeHTTP(rr, req)
				cs := rr.Result().Cookies()
				if rr.Code != 200 || len(cs) != 1 || cs[0].Secure != tc.want || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteLaxMode || (cs[0].MaxAge < 0) != (action == "logout") {
					t.Fatalf("incorrect %s cookie or status %d", action, rr.Code)
				}
				e.jar = cs[0]
			}
		})
	}
}
