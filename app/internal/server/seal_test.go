package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupWithPassword(t *testing.T) {
	e := newEnv(t)
	e.login()
	w := map[string]string{"X-Playtrail": "1"}
	submit(e, e.token(), "single")
	count := func() (n int) {
		e.st.DB.QueryRow(`SELECT count(*) FROM listens`).Scan(&n)
		return
	}
	had := count()
	if had == 0 {
		t.Fatal("nothing to back up")
	}
	if rr := e.do("POST", "/api/v1/export", strings.NewReader(`{"password":"short"}`), w); rr.Code != 400 {
		t.Fatalf("a password anyone can guess: %d", rr.Code)
	}
	if rr := e.do("POST", "/api/v1/export", strings.NewReader(`{"password":"`+strings.Repeat("a", maxBackupPassword+1)+`"}`), w); rr.Code != 400 {
		t.Fatalf("a password that restore would cut off: %d", rr.Code)
	}
	const pw = "wachtwoord met é en 🎵"
	body, _ := json.Marshal(map[string]string{"password": pw})
	rr := e.do("POST", "/api/v1/export", bytes.NewReader(body), w)
	locked := rr.Body.Bytes()
	if rr.Code != 200 || !strings.Contains(rr.Header().Get("Content-Disposition"), ".zip.age") || !bytes.HasPrefix(locked, []byte(ageMagic)) {
		t.Fatalf("export: %d %v", rr.Code, rr.Header())
	}
	if bytes.Contains(locked, []byte("manifest.json")) || bytes.Contains(locked, []byte("playtrail.db")) {
		t.Fatal("the file is readable without the password")
	}

	restore := func(file []byte, password string) (int, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if password != "" {
			mw.WriteField("password", password)
		}
		f, _ := mw.CreateFormFile("file", "b.zip.age")
		f.Write(file)
		mw.Close()
		rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()})
		return rr.Code, rr.Body.String()
	}
	e.st.DB.Exec(`DELETE FROM listens`) // what a failed restore must leave as it is
	flipped := bytes.Clone(locked)
	flipped[len(flipped)/2] ^= 1
	for _, c := range []struct {
		what     string
		file     []byte
		pw, want string
	}{
		{"no password", locked, "", `"need":"password"`},
		{"a wrong password", locked, "not the password", errWrongPassword.Error()},
		{"half a file", locked[:len(locked)/2], pw, errDamaged.Error()},
		{"the last byte is missing", locked[:len(locked)-1], pw, errDamaged.Error()},
		{"only the first line", locked[:len(ageMagic)], pw, errDamaged.Error()},
		{"one bit changed", flipped, pw, errDamaged.Error()},
	} {
		if code, b := restore(c.file, c.pw); code != 422 || !strings.Contains(b, c.want) {
			t.Errorf("%s: %d %s", c.what, code, b)
		}
		if count() != 0 {
			t.Fatalf("%s: the data was replaced", c.what)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*")); len(m) != 0 {
		t.Fatalf("a refused backup got as far as the safety copy: %v", m)
	}
	if code, b := restore(locked, pw); code != 200 || count() != had {
		t.Fatalf("restore: %d %s, %d listens", code, b, count())
	}
	if m, _ := filepath.Glob(filepath.Join(e.dir, ".tmp-*")); len(m) != 0 {
		t.Fatalf("a readable copy stays behind: %v", m)
	}

	// a password that is not needed does no harm
	plain := bytes.Clone(e.do("POST", "/api/v1/export", nil, w).Body.Bytes())
	if code, b := restore(plain, "whatever"); code != 200 {
		t.Fatalf("a backup without a password: %d %s", code, b)
	}
}
