package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// outside answers for the whole internet and remembers which hosts were contacted.
type outside struct {
	mu    sync.Mutex
	hosts []string
}

func (o *outside) RoundTrip(r *http.Request) (*http.Response, error) {
	o.mu.Lock()
	o.hosts = append(o.hosts, r.URL.Host)
	o.mu.Unlock()
	if r.Body != nil {
		r.Body.Close()
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
}

func (o *outside) reset() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	h := o.hosts
	o.hosts = nil
	return h
}

// onlineEnv is a server with every outgoing service set up, whose requests end in the returned outside.
func onlineEnv(t *testing.T) (*tenv, *outside) {
	t.Helper()
	e, o := newEnv(t), &outside{}
	e.srv.HTTP.Transport = egress.Transport{Gate: e.srv, Next: o}
	e.srv.ai.Transport = e.srv.HTTP.Transport
	ep := artwork.DefaultEndpoints()
	ep.SpotifyID, ep.SpotifySecret = "id", "secret"
	all := map[string]bool{"caa": true, "musicbrainz": true, "deezer": true, "itunes": true}
	e.srv.Cfg.RelayURL, e.srv.Cfg.RelayToken = "https://relay.example/1", "x"
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: filepath.Join(e.dir, "images"), Gate: e.srv, ImageTransport: o,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Sources: artwork.Sources(all, ep, &http.Client{Transport: egress.Transport{Next: o}})}
	e.login()
	return e, o
}

// everythingThatGoesOut does all that normally contacts another service.
func everythingThatGoesOut(t *testing.T, e *tenv, tok string) {
	t.Helper()
	w := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	body := `{"listen_type":"single","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Test Band","track_name":"Tune","release_name":"Record","additional_info":{"release_mbid":"11111111-1111-1111-1111-111111111111"}}}]}`
	if rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tok}); rr.Code != 200 {
		t.Fatalf("submit: %d %s", rr.Code, rr.Body)
	}
	e.st.SetSetting(lbFollow.k("user"), "listener")
	e.st.SetSetting(fmFollow.k("user"), "listener")
	e.st.SetSetting(fmFollow.k("key"), strings.Repeat("a", 32))
	stop := make(chan struct{})
	time.AfterFunc(700*time.Millisecond, func() { close(stop) })
	var wg sync.WaitGroup
	wg.Go(func() { e.srv.Art.Run(stop, time.Hour) })
	e.do("GET", "/api/v1/album/1", nil, nil) // looks up the discs
	for _, f := range followers {
		e.srv.followOnce(t.Context(), f)
	}
	e.srv.relayOnce()
	latestRel.Lock()
	latestRel.at, latestRel.tag = time.Time{}, "" // another test may have asked
	latestRel.Unlock()
	e.srv.handleUpdate(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/update", nil)) // the route is for the main user of a hub
	e.st.SetSetting(aiURL, "https://ai.example/v1")
	e.do("POST", "/api/v1/foryou/ai", strings.NewReader(`{}`), w)
	e.do("POST", "/api/v1/images/retry", strings.NewReader(`{}`), w)
	e.do("POST", "/api/v1/images/recheck", strings.NewReader(`{}`), w)
	e.do("POST", "/api/v1/image/album/1", strings.NewReader(`{"url":"https://pictures.example/a.jpg"}`), w)
	e.do("POST", "/api/v1/image/album/1", strings.NewReader(`{"search":true}`), w)
	e.do("POST", "/api/v1/follow/listenbrainz", strings.NewReader(`{"user":"listener"}`), w)
	wg.Wait()
	e.srv.Wait()
}

func setOut(t *testing.T, e *tenv, service string, on bool) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"service": service, "on": on})
	if rr := e.do("POST", "/api/v1/privacy", strings.NewReader(string(b)), map[string]string{"X-Playtrail": "1"}); rr.Code != 200 {
		t.Fatalf("privacy: %d %s", rr.Code, rr.Body)
	}
}

func TestNothingGoesOut(t *testing.T) {
	e, o := onlineEnv(t)
	tok := e.token()
	setOut(t, e, "", false)
	everythingThatGoesOut(t, e, tok)
	if hosts := o.reset(); len(hosts) != 0 {
		t.Fatalf("everything is switched off, but these were contacted: %v", hosts)
	}
	var tries, years, queued, discs int
	e.st.DB.QueryRow(`SELECT (SELECT count(*) FROM image_tries),(SELECT count(*) FROM album_years),(SELECT count(*) FROM relay_queue),
		(SELECT count(*) FROM settings WHERE k LIKE 'discs:%')`).Scan(&tries, &years, &queued, &discs)
	if tries+years+queued+discs != 0 {
		t.Fatalf("lookups that never went out were remembered: tries %d, years %d, relay %d, discs %d", tries, years, queued, discs)
	}
	setOut(t, e, "", true)
	everythingThatGoesOut(t, e, tok)
	hosts := o.reset()
	for _, want := range []string{"api.deezer.com", "itunes.apple.com", "coverartarchive.org", "musicbrainz.org", "accounts.spotify.com",
		"api.listenbrainz.org", "ws.audioscrobbler.com", "relay.example", "api.github.com", "pictures.example", "ai.example"} {
		if !slices.Contains(hosts, want) {
			t.Errorf("switched on again, but %s was not contacted (%v)", want, slices.Compact(slices.Sorted(slices.Values(hosts))))
		}
	}
}

func TestOneServiceOff(t *testing.T) {
	t.Parallel()
	e, o := onlineEnv(t)
	tok := e.token()
	setOut(t, e, "musicbrainz", false)
	everythingThatGoesOut(t, e, tok)
	if hosts := o.reset(); slices.Contains(hosts, "musicbrainz.org") || !slices.Contains(hosts, "api.deezer.com") {
		t.Fatalf("only MusicBrainz is off: %v", hosts)
	}
	var out struct {
		Offline  bool
		Services []outService
	}
	json.Unmarshal(e.do("GET", "/api/v1/privacy", nil, nil).Body.Bytes(), &out)
	for _, s := range out.Services {
		if s.On == (s.ID == "musicbrainz") || (s.Last > 0) == (s.ID == "musicbrainz") {
			t.Errorf("%+v", s)
		}
	}
	if len(out.Services) != len(lookups)+len(connections) || out.Offline {
		t.Fatalf("%+v", out)
	}
	if rr := e.do("POST", "/api/v1/privacy", strings.NewReader(`{"service":"nope","on":false}`), map[string]string{"X-Playtrail": "1"}); rr.Code != 400 {
		t.Fatalf("unknown service: %d", rr.Code)
	}
	e.srv.Cfg.Offline = true
	if e.srv.May("deezer") {
		t.Fatal("PLAYTRAIL_OFFLINE must win from the settings")
	}
	e.srv.Cfg.Offline = false
	e.srv.Cfg.ImageSrc = map[string]bool{"deezer": false, "itunes": true}
	if e.srv.May("deezer") || !e.srv.May("itunes") {
		t.Fatal("a source switched off by an environment variable")
	}
}

func TestMainUserDecidesForEveryone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	h := newHub(t, dir)
	_, _, c := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	call(h, "POST", "/api/v1/users", `{"name":"anna","password":"anna-password"}`, c, "")
	anna := func() *Server { return h.users["anna"].srv }
	may := func(want map[string]bool) {
		t.Helper()
		for s, w := range want {
			if got := anna().May(s); got != w {
				t.Errorf("anna %s: %v, want %v", s, got, w)
			}
		}
	}
	may(map[string]bool{"deezer": true, "listenbrainz": true})
	call(h, "POST", "/api/v1/privacy", `{"service":"deezer","on":false}`, c, "")
	call(h, "POST", "/api/v1/privacy", `{"service":"listenbrainz","on":false}`, c, "") // the main user's own connection
	may(map[string]bool{"deezer": false, "itunes": true, "listenbrainz": true})
	call(h, "POST", "/api/v1/privacy", `{"service":"","on":false}`, c, "")
	h.Close()
	h = newHub(t, dir) // also right after a restart
	defer h.Close()
	may(map[string]bool{"itunes": false, "listenbrainz": false, "link": false})
	_, _, ac := call(h, "POST", "/api/v1/login", `{"username":"anna","password":"anna-password"}`, "", "")
	if _, b, _ := call(h, "GET", "/api/v1/privacy", "", ac, ""); !strings.Contains(b, `"by":"main"`) || !strings.Contains(b, `"offline":false`) {
		t.Fatalf("anna does not see that the main user has it off: %s", b)
	}
	call(h, "POST", "/api/v1/privacy", `{"service":"","on":true}`, ac, "") // she cannot undo that
	may(map[string]bool{"itunes": false})
}

func TestRestoreNeverSwitchesOn(t *testing.T) {
	e := newEnv(t)
	e.login()
	setOut(t, e, "", false)
	setOut(t, e, "deezer", false)
	e.st.SetSetting("follow_fm_key", "mine")
	e.st.SetSetting("out_last:deezer", "5")
	if c := restoreWith(t, e, `INSERT INTO settings(k,v) VALUES('out_off:itunes','1'),('follow_fm_key','theirs'),('out_last:itunes','9')`); c != 200 {
		t.Fatalf("restore: %d", c)
	}
	for k, want := range map[string]string{"out_off": "1", "out_off:deezer": "1", "out_off:itunes": "1", "follow_fm_key": "mine", "out_last:deezer": "5", "out_last:itunes": ""} {
		if got := e.st.Setting(k, ""); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestBackupHoldsNoSecrets(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.token()
	for k := range map[string]bool{"subsonic_token": true, "subsonic_api_key": true, "follow_fm_key": true} {
		e.st.SetSetting(k, "very-secret-value")
	}
	e.st.DB.Exec(`INSERT INTO users(name,hash) VALUES('anna','x'); INSERT INTO twofactor(name,secret) VALUES('anna','x'); INSERT INTO recovery_codes(name,hash) VALUES('anna','x')`)
	p := filepath.Join(t.TempDir(), "copy.db")
	if _, err := e.st.DB.Exec(`VACUUM INTO ?`, p); err != nil {
		t.Fatal(err)
	}
	if err := scrubBackupDB(p); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var secrets, logins int
	st.DB.QueryRow(`SELECT count(*) FROM settings WHERE v='very-secret-value'`).Scan(&secrets)
	st.DB.QueryRow(`SELECT (SELECT count(*) FROM sessions)+(SELECT count(*) FROM tokens)+(SELECT count(*) FROM users)
		+(SELECT count(*) FROM twofactor)+(SELECT count(*) FROM recovery_codes)`).Scan(&logins)
	if secrets != 0 || logins != 0 {
		t.Fatalf("the backup holds %d secrets and %d logins or keys", secrets, logins)
	}
}
