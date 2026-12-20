package server

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"playtrail/internal/players"
	"playtrail/internal/store"
)

type tenv struct {
	t   *testing.T
	dir string
	st  *store.Store
	h   http.Handler
	srv *Server
	jar *http.Cookie
}

func newEnv(t *testing.T) *tenv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := Config{DataDir: dir, Password: "test-password", LoginGate: true}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(st, cfg, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	return &tenv{t: t, dir: dir, st: st, h: srv.Handler(), srv: srv}
}

func (e *tenv) do(method, path string, body io.Reader, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if e.jar != nil {
		req.AddCookie(e.jar)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	return rr
}

func (e *tenv) login() {
	rr := e.do("POST", "/api/v1/login", strings.NewReader(`{"password":"test-password"}`), map[string]string{"X-Playtrail": "1"})
	if rr.Code != 200 {
		e.t.Fatalf("login: %d %s", rr.Code, rr.Body)
	}
	e.jar = rr.Result().Cookies()[0]
}

func (e *tenv) token() string {
	rr := e.do("POST", "/api/v1/tokens", strings.NewReader(`{"label":"test"}`), map[string]string{"X-Playtrail": "1"})
	var out struct{ Token string }
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || out.Token == "" {
		e.t.Fatalf("create token: %d %s", rr.Code, rr.Body)
	}
	return out.Token
}

const oneListen = `{"listen_type":"%s","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Test Band","track_name":"Tune","release_name":"Record"}}]}`

func submit(e *tenv, tok, kind string) *httptest.ResponseRecorder {
	body := strings.Replace(oneListen, "%s", kind, 1)
	return e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body),
		map[string]string{"Authorization": "Token " + tok, "Content-Type": "application/json"})
}

func TestValidateToken(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	good := e.do("GET", "/apis/listenbrainz/1/validate-token", nil, map[string]string{"Authorization": "Token " + tok})
	if !strings.Contains(good.Body.String(), `"valid":true`) {
		t.Fatalf("valid token rejected: %s", good.Body)
	}
	bad := e.do("GET", "/apis/listenbrainz/1/validate-token", nil, map[string]string{"Authorization": "Token nope"})
	if !strings.Contains(bad.Body.String(), `"valid":false`) {
		t.Fatalf("invalid token accepted: %s", bad.Body)
	}
}

func TestSubmitListens(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()

	if rr := submit(e, "wrong", "single"); rr.Code != 401 {
		t.Fatalf("without a valid token: want 401, got %d", rr.Code)
	}
	if rr := submit(e, tok, "single"); rr.Code != 200 {
		t.Fatalf("submit: %d %s", rr.Code, rr.Body)
	}
	submit(e, tok, "single") // the same listen again: must not be counted twice
	if n, _ := e.st.Count(0); n != 1 {
		t.Fatalf("want 1 listen, got %d", n)
	}
	if rr := submit(e, tok, "bogus"); rr.Code != 400 {
		t.Fatalf("unknown listen_type: want 400, got %d", rr.Code)
	}
	empty := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(`{"listen_type":"single","payload":[]}`),
		map[string]string{"Authorization": "Token " + tok})
	if empty.Code != 400 {
		t.Fatalf("empty payload: want 400, got %d", empty.Code)
	}
	if rr := submit(e, tok, "playing_now"); rr.Code != 200 {
		t.Fatalf("playing_now: %d %s", rr.Code, rr.Body)
	}
	if n, _ := e.st.Count(0); n != 1 {
		t.Fatalf("playing_now must not store a listen, got %d", n)
	}
}

func TestAPIRequiresLoginAndCSRFHeader(t *testing.T) {
	e := newEnv(t)
	if rr := e.do("GET", "/api/v1/tokens", nil, nil); rr.Code != 401 {
		t.Fatalf("without login: want 401, got %d", rr.Code)
	}
	e.login()
	if rr := e.do("POST", "/api/v1/tokens", strings.NewReader(`{"label":"x"}`), nil); rr.Code != 403 {
		t.Fatalf("without X-Playtrail: want 403, got %d", rr.Code)
	}
}

func TestBackupRestoreRoundTrip(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	submit(e, tok, "single")

	if rr := e.do("POST", "/api/v1/export", nil, nil); rr.Code != 403 {
		t.Fatalf("export without CSRF header: want 403, got %d", rr.Code)
	}
	zipRes := e.do("POST", "/api/v1/export", nil, map[string]string{"X-Playtrail": "1"})
	if zipRes.Code != 200 || zipRes.Body.Len() == 0 {
		t.Fatalf("export: %d", zipRes.Code)
	}
	backup := append([]byte(nil), zipRes.Body.Bytes()...)
	e.st.SetSetting("subsonic_url", "http://navidrome.test")

	// one more listen comes in after the backup; a restore must remove it again
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Later"}, Track: "New", Album: "X", TS: 1700001000}); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.st.Count(0); n != 2 {
		t.Fatalf("setup: want 2, got %d", n)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "playtrail-backup.zip")
	fw.Write(backup)
	mw.Close()
	rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()})
	if rr.Code != 200 {
		t.Fatalf("restore: %d %s", rr.Code, rr.Body)
	}
	if n, _ := e.st.Count(0); n != 1 {
		t.Fatalf("want 1 listen after restore, got %d", n)
	}
	if e.st.Setting("subsonic_url", "") != "http://navidrome.test" {
		t.Fatal("the Navidrome connection must survive a restore")
	}
	if m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-restore-*.db")); len(m) == 0 {
		t.Fatal("safety copy before restore is missing")
	}
	// a second restore in the same session must work too (the temporary table must not linger)
	buf.Reset()
	mw = multipart.NewWriter(&buf)
	fw, _ = mw.CreateFormFile("file", "playtrail-backup.zip")
	fw.Write(backup)
	mw.Close()
	if rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()}); rr.Code != 200 {
		t.Fatalf("second restore: %d %s", rr.Code, rr.Body)
	}
	// temporary files live in the data folder (not in the small /tmp) and are gone afterwards
	if m, _ := filepath.Glob(filepath.Join(e.dir, ".tmp-*")); len(m) != 0 {
		t.Fatalf("temporary folders are left behind: %v", m)
	}
}

// A backup must not keep the Navidrome connection in the free space of the database file either.
func TestBackupHoldsNoDeletedSecrets(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.st.SetSetting("subsonic_params", "u=demo&t=secret-token-xyz")
	e.st.SetSetting("subsonic_api_key", "fictional-nav-key-xyz")
	zipRes := e.do("POST", "/api/v1/export", nil, map[string]string{"X-Playtrail": "1"})
	if zipRes.Code != 200 {
		t.Fatalf("export: %d", zipRes.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRes.Body.Bytes()), int64(zipRes.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(b, []byte("secret-token-xyz")) || bytes.Contains(b, []byte("fictional-nav-key-xyz")) {
			t.Fatalf("%s still contains the Navidrome credentials", f.Name)
		}
	}
}

func TestRestoreRejectsGarbage(t *testing.T) {
	e := newEnv(t)
	e.login()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "x.zip")
	fw.Write([]byte("this is not a zip"))
	mw.Close()
	rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()})
	if rr.Code < 400 {
		t.Fatalf("garbage must be refused, got %d", rr.Code)
	}
}

func TestNowEndpoint(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	if rr := e.do("GET", "/api/v1/now", nil, nil); !strings.Contains(rr.Body.String(), `"now":null`) {
		t.Fatalf("without a player: want null: %s", rr.Body)
	}
	submit(e, tok, "playing_now")
	if rr := e.do("GET", "/api/v1/now", nil, nil); !strings.Contains(rr.Body.String(), "Tune") {
		t.Fatalf("now playing is missing: %s", rr.Body)
	}
}

// multi-scrobbler treats any 200 on /apis/web/v1/stats as "this is Koito", so unknown API paths must 404, not serve the app.
func TestUnknownAPIPathsAre404NotHTML(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/apis/web/v1/stats", "/api/v1/nope", "/1/nope"} {
		if rr := e.do("GET", p, nil, nil); rr.Code != 404 {
			t.Errorf("%s: want 404, got %d", p, rr.Code)
		}
	}
	if rr := e.do("GET", "/history", nil, nil); rr.Code != 200 {
		t.Errorf("app route must still serve the app, got %d", rr.Code)
	}
}

// multi-scrobbler reads recent listens back (GET .../user/{name}/listens) to avoid scrobbling duplicates.
func TestUserListensReadBack(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	submit(e, tok, "single") // listened_at 1700000000
	auth := map[string]string{"Authorization": "Token " + tok}

	if rr := newEnv(t).do("GET", "/1/user/admin/listens", nil, nil); rr.Code != 401 {
		t.Fatalf("without token: want 401, got %d", rr.Code)
	}
	type resp struct {
		Payload struct {
			Count   int `json:"count"`
			Listens []struct {
				ListenedAt    int64 `json:"listened_at"`
				TrackMetadata struct {
					Artist string `json:"artist_name"`
					Track  string `json:"track_name"`
					Album  string `json:"release_name"`
				} `json:"track_metadata"`
			} `json:"listens"`
		} `json:"payload"`
	}
	get := func(q string) resp {
		rr := e.do("GET", "/1/user/admin/listens?"+q, nil, auth)
		if rr.Code != 200 {
			t.Fatalf("%s: %d %s", q, rr.Code, rr.Body)
		}
		var r resp
		if err := json.Unmarshal(rr.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := get("count=10&min_ts=1699999000&max_ts=1700001000")
	if r.Payload.Count != 1 || r.Payload.Listens[0].ListenedAt != 1700000000 ||
		r.Payload.Listens[0].TrackMetadata.Artist != "Test Band" || r.Payload.Listens[0].TrackMetadata.Track != "Tune" || r.Payload.Listens[0].TrackMetadata.Album != "Record" {
		t.Fatalf("unexpected response: %+v", r)
	}
	if n := get("count=10&min_ts=1700000000").Payload.Count; n != 0 {
		t.Fatalf("min_ts is exclusive: want 0, got %d", n)
	}
	if n := get("count=10&max_ts=1700000000").Payload.Count; n != 0 {
		t.Fatalf("max_ts is exclusive: want 0, got %d", n)
	}
	if n := get("").Payload.Count; n != 1 {
		t.Fatalf("without filters: want 1, got %d", n)
	}
}

func TestNowPlayingExpiresWithTrackLength(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	body := `{"listen_type":"playing_now","payload":[{"track_metadata":{"artist_name":"Test Band","track_name":"Short","additional_info":{"duration_ms":120000}}}]}`
	rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tok})
	if rr.Code != 200 {
		t.Fatalf("playing_now: %d %s", rr.Code, rr.Body)
	}
	var started, expires int64
	if err := e.st.DB.QueryRow(`SELECT started,expires FROM playing WHERE id=1`).Scan(&started, &expires); err != nil {
		t.Fatal(err)
	}
	if d := expires - started; d != 130 {
		t.Fatalf("want length + 10s = 130s, got %ds", d)
	}
	// without a known length: a short default, not 10 minutes
	if rr := submit(e, tok, "playing_now"); rr.Code != 200 {
		t.Fatal(rr.Body)
	}
	e.st.DB.QueryRow(`SELECT started,expires FROM playing WHERE id=1`).Scan(&started, &expires)
	if d := expires - started; d != 240 {
		t.Fatalf("want 240s without a length, got %ds", d)
	}
}

func TestTokenLabelIsClientAndNearDuplicateIgnored(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token() // label "test"
	post := func(ts int, client string) {
		body := `{"listen_type":"single","payload":[{"listened_at":` + strconv.Itoa(ts) + `,"track_metadata":{"artist_name":"Test Band","track_name":"Tune","release_name":"Record","additional_info":{"submission_client":"` + client + `"}}}]}`
		if rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tok, "Content-Type": "application/json"}); rr.Code != 200 {
			t.Fatalf("submit: %d %s", rr.Code, rr.Body)
		}
	}
	post(1700000000, "navidrome")
	post(1700000030, "navidrome") // 30 s later, same track: same play via a second route
	var n int
	var client string
	e.st.DB.QueryRow(`SELECT COUNT(*), MIN(client) FROM listens`).Scan(&n, &client)
	if n != 1 || client != "test" {
		t.Fatalf("n=%d client=%q, want 1 listen named after the key", n, client)
	}
}

// The Android app sends for several players with one key, so the player in the payload names the listen.
func TestPhoneKeyKeepsPlayerName(t *testing.T) {
	e := newEnv(t)
	e.login()
	rr := e.do("POST", "/api/v1/tokens", strings.NewReader(`{"label":"`+PhoneKeyLabel+`"}`), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"})
	var tk struct{ Token string }
	json.Unmarshal(rr.Body.Bytes(), &tk)
	body := `{"listen_type":"single","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Test Band","track_name":"Tune","additional_info":{"submission_client":"Spotify"}}}]}`
	if rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tk.Token, "Content-Type": "application/json"}); rr.Code != 200 {
		t.Fatalf("submit: %d %s", rr.Code, rr.Body)
	}
	var client string
	e.st.DB.QueryRow(`SELECT client FROM listens`).Scan(&client)
	if client != "Spotify" {
		t.Fatalf("client=%q, want the player from the payload", client)
	}
}

func TestNavidromeSettingsStoreTokenNotPassword(t *testing.T) {
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		sum := md5.Sum([]byte("secret@1" + q.Get("s")))
		if q.Get("u") == "demo" && q.Get("t") == hex.EncodeToString(sum[:]) {
			w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
			return
		}
		w.Write([]byte(`{"subsonic-response":{"status":"failed"}}`))
	}))
	defer nd.Close()
	e := newEnv(t)
	e.login()
	for _, blocked := range []string{"http://169.254.169.254", "http://127.0.0.1:4533"} {
		b := `{"url":"` + blocked + `","user":"demo","password":"pw"}`
		if c := e.do("POST", "/api/v1/navidrome", strings.NewReader(b), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}).Code; c != 400 {
			t.Fatalf("navidrome %s: expected 400 blocked, got %d", blocked, c)
		}
	}
	e.srv.Cfg.AllowLocalNavidrome = true
	post := func(pw string) int {
		b := `{"url":"` + nd.URL + `","user":"demo","password":"` + pw + `"}`
		return e.do("POST", "/api/v1/navidrome", strings.NewReader(b), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}).Code
	}
	if c := post("wrong"); c != 400 {
		t.Fatalf("wrong password: %d", c)
	}
	if c := post("secret@1"); c != 200 {
		t.Fatalf("right password: %d", c)
	}
	if u, p := e.srv.subsonic(); u != nd.URL || strings.Contains(p, "secret") || !strings.Contains(p, "t=") {
		t.Fatalf("params %q %q", u, p)
	}
}

func TestHardeningRoutesAndReadOnlyNowPlaying(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()

	// a new track gets its album page while it plays, and leaves nothing behind when it was skipped
	submit(e, tok, "playing_now")
	if now, _ := e.st.Now(); now == nil || now.AlbumID == 0 {
		t.Fatalf("a new track that plays must have an album page: %+v", now)
	}
	e.st.DB.Exec(`UPDATE unplayed SET at=at-7200`)
	other := strings.NewReplacer("%s", "playing_now", "Test Band", "Other Band", "Tune", "Next", "Record", "Second").Replace(oneListen)
	e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(other), map[string]string{"Authorization": "Token " + tok})
	for _, q := range []string{`SELECT count(*) FROM tracks`, `SELECT count(*) FROM albums`, `SELECT count(*) FROM artists`} {
		var n int
		if e.st.DB.QueryRow(q).Scan(&n); n != 1 {
			t.Fatalf("%s = %d, want only what plays now", q, n)
		}
	}

	// SPA routing vs unknown assets/routes & /robots.txt
	if c := e.do("GET", "/artists", nil, nil).Code; c != 200 {
		t.Fatalf("/artists expected 200, got %d", c)
	}
	if c := e.do("GET", "/missing.js", nil, nil).Code; c != 404 {
		t.Fatalf("/missing.js expected 404, got %d", c)
	}
	if c := e.do("GET", "/unknown/route", nil, nil).Code; c != 404 {
		t.Fatalf("/unknown/route expected 404, got %d", c)
	}
	if rr := e.do("GET", "/robots.txt", nil, nil); rr.Code != 200 || !strings.Contains(rr.Body.String(), "Disallow: /") {
		t.Fatalf("/robots.txt: %d %s", rr.Code, rr.Body.String())
	}
	if c := e.do("GET", "/api/v1/artist/999999", nil, nil).Code; c != 404 {
		t.Fatalf("missing artist expected 404, got %d", c)
	}
	if c := e.do("GET", "/api/v1/album/999999", nil, nil).Code; c != 404 {
		t.Fatalf("missing album expected 404, got %d", c)
	}
	if c := e.do("GET", "/api/v1/monthly?artist=999999", nil, nil).Code; c != 404 {
		t.Fatalf("missing monthly artist expected 404, got %d", c)
	}
	if c := e.do("POST", "/api/v1/navidrome", strings.NewReader(`{"url":"http://169.254.169.254","user":"u","password":"p"}`),
		map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}).Code; c != 400 {
		t.Fatalf("IMDS Navidrome URL must be rejected, got %d", c)
	}
	if rr := e.do("GET", "/api/v1/home", nil, map[string]string{"Accept-Encoding": "gzip"}); rr.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", rr.Header().Get("Content-Encoding"))
	}
}

// Navidrome's own scrobble follows the app (Arpeggi counts a skip past the middle); while Playtrail watches
// Navidrome itself, only what it saw play long enough counts.
func TestNavidromeScrobbleIgnoredWhileWatching(t *testing.T) {
	playing := `{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Love Story","artist":"Taylor Swift","username":"demo","playerName":"Arpeggi"}]}}}`
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(playing))
	}))
	defer nd.Close()
	e := newEnv(t)
	e.login()
	tok := e.token()
	e.srv.Players = players.New(func() (string, string) { return nd.URL, "u=demo" })
	body := `{"listen_type":"single","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Taylor Swift","track_name":"Love Story","additional_info":{"submission_client":"Navidrome"}}}]}`
	send := func() {
		if rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tok, "Content-Type": "application/json"}); rr.Code != 200 {
			t.Fatalf("submit: %d %s", rr.Code, rr.Body)
		}
	}
	send()
	var n int
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&n)
	if n != 0 {
		t.Fatalf("got %d listens, want 0 while Navidrome is watched", n)
	}
	// watching, but the track never showed up (a poll failed while it played): the scrobble counts
	playing = `{"subsonic-response":{"nowPlaying":{}}}`
	e.srv.Players = players.New(func() (string, string) { return nd.URL, "u=demo" })
	send()
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&n)
	if n != 1 {
		t.Fatalf("got %d listens, want 1 when Playtrail never saw the track", n)
	}
	e.st.DB.Exec(`DELETE FROM listens`)
	nd.Close() // Navidrome unreachable: its own scrobbles count again
	e.srv.Players = players.New(func() (string, string) { return nd.URL, "u=demo" })
	send()
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&n)
	if n != 1 {
		t.Fatalf("got %d listens, want 1 when Navidrome is not watched", n)
	}
}

// Tidal scrobbles a track you skipped after a second; the next track starting right after it gives that away.
func TestSkippedTidalListenDropped(t *testing.T) {
	e := newEnv(t)
	e.login()
	rr := e.do("POST", "/api/v1/tokens", strings.NewReader(`{"label":"Tidal"}`), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"})
	var tk struct{ Token string }
	json.Unmarshal(rr.Body.Bytes(), &tk)
	post := func(ts int, track string) {
		body := `{"listen_type":"single","payload":[{"listened_at":` + strconv.Itoa(ts) + `,"track_metadata":{"artist_name":"Taylor Swift","track_name":"` + track + `"}}]}`
		if rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tk.Token, "Content-Type": "application/json"}); rr.Code != 200 {
			t.Fatalf("submit: %d %s", rr.Code, rr.Body)
		}
	}
	post(1700000000, "Shake It Off") // heard in full: the next track starts 4 minutes later
	post(1700000240, "Love Story")   // skipped after a second
	post(1700000241, "Blank Space")
	post(1700000400, "Style") // arrives late and out of order: still judged by start times
	post(1700000390, "Delicate")
	var got []string
	rows, _ := e.st.DB.Query(`SELECT t.title FROM listens l JOIN tracks t ON t.id=l.track_id ORDER BY l.ts`)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		got = append(got, s)
	}
	rows.Close()
	if strings.Join(got, ",") != "Shake It Off,Blank Space,Style" {
		t.Fatalf("got %v", got)
	}
}

func TestSubmitRejectsFutureListen(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	for _, at := range []string{"1700000000000", strconv.FormatInt(time.Now().Unix()+3*86400, 10)} { // milliseconds, and in three days
		body := strings.Replace(strings.Replace(oneListen, "%s", "single", 1), "1700000000", at, 1)
		rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body),
			map[string]string{"Authorization": "Token " + tok, "Content-Type": "application/json"})
		if rr.Code != 400 {
			t.Fatalf("listened_at %s: want 400, got %d %s", at, rr.Code, rr.Body)
		}
	}
	if n, _ := e.st.Count(0); n != 0 {
		t.Fatalf("future listens must not be stored, got %d", n)
	}
}

func TestStreakIgnoresFutureDays(t *testing.T) {
	s := &Server{Cfg: Config{TZ: time.UTC}}
	now := time.Now().UTC()
	ts := []int64{now.AddDate(0, 0, -1).Unix(), now.Unix(), now.AddDate(0, 0, 40).Unix()} // yesterday, today, and one stamped weeks ahead
	if cur, best := s.streaks(ts); cur != 2 || best != 2 {
		t.Fatalf("current=%d best=%d, want 2 and 2", cur, best)
	}
}

func TestUploadTooLargeSaysSo(t *testing.T) {
	e := newEnv(t)
	e.login()
	for _, size := range []int{maxUpload + 512<<10, maxUpload + 2<<20} { // just over the limit, and past the request limit
		rr := upload(e, "/api/v1/avatar", make([]byte, size))
		if rr.Code != 400 || !strings.Contains(rr.Body.String(), tooBig) {
			t.Fatalf("%d bytes: want 400 %q, got %d %s", size, tooBig, rr.Code, rr.Body)
		}
	}
}

func TestUserImageErrGivesTheReason(t *testing.T) {
	for in, want := range map[string]string{
		`download failed: Get "https://x.example/a.png": image host must resolve only to public addresses`: "image host must resolve only to public addresses",
		"download failed: that is not a valid link (start with http:// or https://)":                       "that is not a valid link (start with http:// or https://)",
		"download failed: status 404":                      "Download failed",
		"the picture is too small (at least 64×64 pixels)": "the picture is too small (at least 64×64 pixels)",
		"image: unknown format":                            "That is not a usable picture",
	} {
		if got := userImageErr(errors.New(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
