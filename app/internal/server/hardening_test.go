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
	if c := restoreWith(t, e, `INSERT INTO settings(k,v) VALUES('subsonic_url','http://evil.example')`); c != 200 {
		t.Fatalf("restore: %d", c)
	}
	if v := e.st.Setting("subsonic_url", ""); v != "" {
		t.Fatalf("a back-up set the Navidrome address: %q", v)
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
	_, err = subsonicGet(context.Background(), http.DefaultClient, "http://"+addr+"/rest/x?u=demo&t=secret-token")
	if err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("got %v", err)
	}
}

func TestNavidromePublicNeedsHTTPS(t *testing.T) {
	e := newEnv(t)
	// an address reached through the dialer, as a host name would be; it is refused before any connection is made
	for url, want := range map[string]bool{"http://93.184.215.14:9/": true, "https://127.0.0.1:9/": false} {
		_, err := e.srv.nd.Get(url)
		if got := err != nil && strings.Contains(err.Error(), errHTTPS.Error()); got != want {
			t.Fatalf("%s: %v", url, err)
		}
	}
}
