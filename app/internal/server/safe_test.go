package server

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/store"
)

var jsonHdr = map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}

func backupOf(t *testing.T, e *tenv) []byte {
	t.Helper()
	rr := e.do("POST", "/api/v1/export", nil, jsonHdr)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	return rr.Body.Bytes()
}

// A restore that fails leaves the listens and the pictures as they were, wherever it stops.
func TestFailedRestoreChangesNothing(t *testing.T) {
	defer func() { rename = os.Rename }()
	for name, breakIt := range map[string]func(e *tenv){
		"old pictures cannot move": func(e *tenv) { rename = func(string, string) error { return errors.New("busy") } },
		"new pictures cannot move": func(e *tenv) {
			rename = func(a, b string) error {
				if strings.Contains(a, "staging") {
					return errors.New("busy")
				}
				return os.Rename(a, b)
			}
		},
		"no safety copy": func(e *tenv) { // a file where the folder should be
			if err := os.WriteFile(filepath.Join(e.dir, "backups"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			rename = os.Rename
			e, id, _ := curateEnv(t)
			if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
				t.Fatal(rr.Code)
			}
			img := e.st.Image("album", id)
			other := newEnv(t)
			other.login()
			if _, _, err := other.st.AddListen(store.Listen{Artists: []string{"Else"}, Album: "Else", Track: "Else", TS: 1000}); err != nil {
				t.Fatal(err)
			}
			file := backupOf(t, other)
			breakIt(e)
			if rr := upload(e, "/api/v1/restore", file); rr.Code != 500 {
				t.Fatal(rr.Code, rr.Body)
			}
			var n int
			e.st.DB.QueryRow(`SELECT count(*) FROM artists WHERE name='Else'`).Scan(&n)
			if n != 0 || e.st.Image("album", id) != img {
				t.Error("the database was replaced")
			}
			if _, err := os.Stat(filepath.Join(e.dir, "images", img[:2], img)); err != nil {
				t.Error("the pictures were replaced:", err)
			}
			for _, p := range []string{"images.*", "backups/*"} {
				if left, _ := filepath.Glob(filepath.Join(e.dir, p)); len(left) > 0 {
					t.Error("left behind:", left)
				}
			}
			rename = os.Rename
			os.Remove(filepath.Join(e.dir, "backups"))
			if rr := upload(e, "/api/v1/restore", file); rr.Code != 200 {
				t.Fatal("and then it works:", rr.Code, rr.Body)
			}
		})
	}
}

// Files that turn out not to be a good backup must not push out the copies of the last good state.
func TestBadBackupKeepsTheSafetyCopies(t *testing.T) {
	e, _, _ := curateEnv(t)
	var before []string
	for range keepCopies {
		p, err := e.srv.safetyCopy("merge")
		if err != nil {
			t.Fatal(err)
		}
		before = append(before, p)
	}
	for _, q := range []string{`CREATE VIEW x AS SELECT 1`, `DROP TABLE listens`, `PRAGMA foreign_keys=OFF; DELETE FROM tracks`} {
		if rr := upload(e, "/api/v1/restore", changedBackup(t, backupOf(t, e), q)); rr.Code != 422 {
			t.Fatalf("%s: %d %s", q, rr.Code, rr.Body)
		}
	}
	now, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*"))
	if strings.Join(now, "\n") != strings.Join(before, "\n") {
		t.Fatalf("copies are now %v, want %v", now, before)
	}
}

// changedBackup is a backup whose database went through q.
func changedBackup(t *testing.T, file []byte, q string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		in, _ := f.Open()
		b, _ := io.ReadAll(in)
		if f.Name == "playtrail.db" {
			p := filepath.Join(t.TempDir(), "x.db")
			os.WriteFile(p, b, 0o644)
			db, _ := sql.Open("sqlite", "file:"+p)
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
			db.Close()
			b, _ = os.ReadFile(p)
		}
		w, _ := zw.Create(f.Name)
		w.Write(b)
	}
	zw.Close()
	return out.Bytes()
}

func TestHalfSafetyCopyDoesNotCount(t *testing.T) {
	e := newEnv(t)
	check := wholeDB
	defer func() { wholeDB = check }()
	for range keepCopies {
		if _, err := e.srv.safetyCopy("merge"); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(e.dir, "backups")
	good, _ := os.ReadDir(dir)
	wholeDB = func(p string) error {
		if safetyName.MatchString(filepath.Base(p)) {
			t.Error("a copy that is not checked yet has its final name")
		}
		return errors.New("disk full")
	}
	if _, err := e.srv.safetyCopy("merge"); err == nil {
		t.Fatal("no error")
	}
	if left, _ := os.ReadDir(dir); len(left) != len(good) {
		t.Fatalf("%d files, want %d", len(left), len(good))
	}
	os.WriteFile(filepath.Join(dir, halfCopy+"before-merge-x.db"), []byte("x"), 0o644) // the server stopped halfway
	e.srv.Tidy()
	if left, _ := os.ReadDir(dir); len(left) != len(good) {
		t.Fatalf("after a restart: %d files, want %d", len(left), len(good))
	}
	p := filepath.Join(e.dir, "bad.db")
	os.WriteFile(p, bytes.Repeat([]byte("no database "), 1000), 0o644)
	if check(p) == nil {
		t.Fatal("a damaged copy passes")
	}
}

// onWrite is an answer that lets something happen when it starts.
type onWrite struct {
	*httptest.ResponseRecorder
	first func()
}

func (w *onWrite) Write(b []byte) (int, error) {
	if f := w.first; f != nil {
		w.first = nil
		f()
	}
	return w.ResponseRecorder.Write(b)
}

// A picture that is replaced while a backup is being made is still in that backup: its database refers to it.
func TestBackupHasThePicturesOfItsDatabase(t *testing.T) {
	e, id, _ := curateEnv(t)
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	img, images := e.st.Image("album", id), filepath.Join(e.dir, "images")
	w := &onWrite{httptest.NewRecorder(), func() {
		if err := e.st.ClearImage("album", id); err != nil {
			t.Error(err)
		}
		e.st.DeleteUnreferencedImage(images, img)
	}}
	r := httptest.NewRequest("POST", "/api/v1/export", nil)
	e.srv.exportAll(w, r)
	if _, err := os.Stat(filepath.Join(images, img[:2], img)); err == nil {
		t.Error("the picture is not deleted afterwards")
	}
	if rr := upload(e, "/api/v1/restore", w.Body.Bytes()); rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	if _, err := os.Stat(filepath.Join(images, img[:2], img)); err != nil || e.st.Image("album", id) != img {
		t.Fatal("the backup misses a picture its database refers to:", err)
	}
}

// Two albums can share a picture: it goes with the last one.
func TestSharedPictureStaysForTheOther(t *testing.T) {
	e, id, _ := curateEnv(t)
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Else"}, Album: "Else", Track: "Else", TS: 1000}); err != nil {
		t.Fatal(err)
	}
	var other int64
	e.st.DB.QueryRow(`SELECT id FROM albums WHERE title='Else'`).Scan(&other)
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	img, images := e.st.Image("album", id), filepath.Join(e.dir, "images")
	if err := e.st.SetImage("album", other, img); err != nil {
		t.Fatal(err)
	}
	for i, x := range []int64{id, other} {
		if err := e.st.ClearImage("album", x); err != nil {
			t.Fatal(err)
		}
		e.st.DeleteUnreferencedImage(images, img)
		if _, err := os.Stat(filepath.Join(images, img[:2], img)); (err == nil) != (i == 0) {
			t.Fatalf("after %d of 2: %v", i+1, err)
		}
	}
}
