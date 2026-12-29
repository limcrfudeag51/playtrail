package server

import (
	"archive/zip"
	"bytes"
	"context"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/store"
)

// restoreWith restores a back-up whose database was changed by the given SQL.
func restoreWith(t *testing.T, e *tenv, sql ...string) int {
	t.Helper()
	p := filepath.Join(t.TempDir(), "b.db")
	st, err := store.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	st.DB.SetMaxOpenConns(1)
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Restored", TS: 1700000000})
	for _, q := range append([]string{`PRAGMA foreign_keys=OFF`}, sql...) {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	st.Close()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var zb, body bytes.Buffer
	zw := zip.NewWriter(&zb)
	for name, b := range map[string][]byte{"manifest.json": []byte(`{"app":"playtrail","version":1}`), "playtrail.db": raw} {
		f, _ := zw.Create(name)
		f.Write(b)
	}
	zw.Close()
	mw := multipart.NewWriter(&body)
	f, _ := mw.CreateFormFile("file", "b.zip")
	f.Write(zb.Bytes())
	mw.Close()
	return e.do("POST", "/api/v1/restore", &body, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()}).Code
}

func TestTamperedBackup(t *testing.T) {
	e := newEnv(t)
	e.login()
	if c := restoreWith(t, e, `INSERT INTO settings(k,v) VALUES('subsonic_url','http://evil.example'),('jellyfin_url','http://evil.example')`); c != 200 {
		t.Fatalf("restore: %d", c)
	}
	if v := e.st.Setting("subsonic_url", "") + e.st.Setting("jellyfin_url", ""); v != "" {
		t.Fatalf("a back-up set the address of Navidrome or Jellyfin: %q", v)
	}
	if c := restoreWith(t, e, `ALTER TABLE links RENAME TO x`, `CREATE VIEW links AS SELECT * FROM x`); c != 422 {
		t.Fatalf("view instead of a table: %d", c)
	}
	if c := restoreWith(t, e, `UPDATE tracks SET album_id=999`); c != 422 {
		t.Fatalf("track without an album: %d", c)
	}
	if n, _ := e.st.Count(0); n != 1 {
		t.Fatalf("a refused back-up changed the data: %d listens", n)
	}
}

func TestNavidromeLoginStaysOutOfErrors(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close() // nothing listens here any more
	_, err = subsonicGet(context.Background(), http.DefaultClient, "http://"+addr+"/rest/x", "u=demo&t=secret-token")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("got %v", err)
	}
}

func TestNavidromePublicNeedsHTTPS(t *testing.T) {
	e := newEnv(t)
	// an address reached through the dialer, as a host name would be; it is refused before any connection is made
	for url, want := range map[string]bool{"http://93.184.215.14:9/": true, "https://127.0.0.1:9/": false} {
		_, err := e.srv.own.Get(url)
		if got := err != nil && strings.Contains(err.Error(), errHTTPS.Error()); got != want {
			t.Fatalf("%s: %v", url, err)
		}
	}
}

func TestLoginRequiresCSRFHeader(t *testing.T) {
	e := newEnv(t)
	// Without X-Playtrail header: refused before touching rate limit or setting a cookie.
	for i := 0; i < 12; i++ {
		rr := e.do("POST", "/api/v1/login", strings.NewReader(`{"password":"test-password"}`), map[string]string{"Content-Type": "text/plain"})
		if rr.Code != 403 {
			t.Fatalf("attempt %d without X-Playtrail: got %d, want 403", i, rr.Code)
		}
		if len(rr.Result().Cookies()) != 0 {
			t.Fatal("cookie set without X-Playtrail header")
		}
	}
	// Legitimate login with X-Playtrail still works (rate limit was not burned by cross-site probes).
	rr := e.do("POST", "/api/v1/login", strings.NewReader(`{"password":"test-password"}`), map[string]string{"X-Playtrail": "1"})
	if rr.Code != 200 {
		t.Fatalf("valid login after CSRF rejections: got %d (%s), want 200", rr.Code, rr.Body.String())
	}
}

func TestUpdateAdminOnlyAndDisableFlag(t *testing.T) {
	dir := t.TempDir()
	h := newHub(t, dir)
	defer h.Close()
	_, _, admin := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	if code, b, _ := call(h, "POST", "/api/v1/users", `{"name":"bob","password":"bob-secret-123"}`, admin, ""); code != 200 {
		t.Fatalf("add user: %d %s", code, b)
	}
	_, _, bob := call(h, "POST", "/api/v1/login", `{"username":"bob","password":"bob-secret-123"}`, "", "")
	if code, _, _ := call(h, "GET", "/api/v1/update", "", bob, ""); code != 403 {
		t.Fatalf("non-admin GET /api/v1/update: got %d, want 403", code)
	}
	h.main.srv.Cfg.DisableUpdates = true
	if code, _, _ := call(h, "GET", "/api/v1/update", "", admin, ""); code != 404 {
		t.Fatalf("disabled GET /api/v1/update: got %d, want 404", code)
	}
	if _, body, _ := call(h, "GET", "/api/v1/me", "", admin, ""); !strings.Contains(body, `"updates":false`) {
		t.Fatalf("GET /api/v1/me should report updates:false when disabled, got %s", body)
	}
}

func TestRenameHidesInternalDBErrors(t *testing.T) {
	e := newEnv(t)
	e.login()
	rr := e.do("POST", "/api/v1/artists/1/rename", strings.NewReader(`{"name":""}`), map[string]string{"X-Playtrail": "1"})
	if rr.Code != 400 || !strings.Contains(rr.Body.String(), "1 to 120") {
		t.Fatalf("empty name: got %d %s", rr.Code, rr.Body.String())
	}
	// Trigger an unexpected SQLite error inside Rename (while keeping sessions working) and verify raw DB details are not returned.
	if _, err := e.st.DB.Exec(`PRAGMA foreign_keys=OFF; DROP TABLE artists`); err != nil {
		t.Fatal(err)
	}
	rr = e.do("POST", "/api/v1/artists/1/rename", strings.NewReader(`{"name":"Valid Name"}`), map[string]string{"X-Playtrail": "1"})
	if rr.Code != 500 || !strings.Contains(rr.Body.String(), "Saving failed") || strings.Contains(rr.Body.String(), "no such table") {
		t.Fatalf("db error leaked: got %d %s", rr.Code, rr.Body.String())
	}
}
