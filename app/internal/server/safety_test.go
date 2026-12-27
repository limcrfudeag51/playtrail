package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

var writeHdr = map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}

// restoreEnv is a library with one listen and a picture of its own, and a backup of another one with two listens.
func restoreEnv(t *testing.T) (e *tenv, album int64, picture string, backup []byte) {
	t.Helper()
	other := newEnv(t)
	other.login()
	for i := range 2 {
		if _, _, err := other.st.AddListen(store.Listen{Artists: []string{"Other"}, Track: "Tune", TS: int64(1700000000 + i*900)}); err != nil {
			t.Fatal(err)
		}
	}
	backup = other.do("POST", "/api/v1/export", nil, writeHdr).Body.Bytes()
	e, album, _ = curateEnv(t)
	if rr := upload(e, "/api/v1/image/album/"+id64(album), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	picture = e.st.Image("album", album)
	return e, album, picture, backup
}

func there(path ...string) bool { _, err := os.Stat(filepath.Join(path...)); return err == nil }

// intact: the library and the pictures are the ones of before the restore, with nothing left behind.
func intact(t *testing.T, e *tenv, album int64, picture string, listens int64) {
	t.Helper()
	if n, _ := e.st.Count(0); int64(n) != listens {
		t.Errorf("%d listens, want the %d of before", n, listens)
	}
	if e.st.Image("album", album) != picture || !there(e.dir, "images", picture[:2], picture) {
		t.Error("the picture of before is gone")
	}
	if left, _ := filepath.Glob(filepath.Join(e.dir, "images.*")); len(left) > 0 {
		t.Error("left behind:", left)
	}
}

func TestFailedRestoreChangesNothing(t *testing.T) {
	defer func() { rename = os.Rename }()
	for name, fails := range map[string]func(from, to string) bool{
		"old pictures stay put":  func(from, _ string) bool { return filepath.Base(from) == "images" },
		"new pictures stay away": func(from, _ string) bool { return strings.HasPrefix(filepath.Base(from), "images.staging-") },
	} {
		e, album, picture, backup := restoreEnv(t)
		before, _ := e.st.Count(0)
		rename = func(from, to string) error {
			if fails(from, to) {
				return errors.New("read-only")
			}
			return os.Rename(from, to)
		}
		if rr := upload(e, "/api/v1/restore", backup); rr.Code != 500 {
			t.Fatalf("%s: %d %s", name, rr.Code, rr.Body)
		}
		intact(t, e, album, picture, int64(before))
		rename = os.Rename
		if rr := upload(e, "/api/v1/restore", backup); rr.Code != 200 {
			t.Fatalf("%s: a second try: %d %s", name, rr.Code, rr.Body)
		}
	}
}

// The database refuses at the very last moment, with the pictures already swapped.
func TestRestoreThatCannotBeSavedChangesNothing(t *testing.T) {
	e, album, picture, backup := restoreEnv(t)
	before, _ := e.st.Count(0)
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "in.zip"), backup, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer func() { rename = os.Rename }()
	rename = func(from, to string) error {
		if err := os.Rename(from, to); err != nil || filepath.Base(to) != "images" || !strings.Contains(from, "staging") {
			return err
		}
		cancel() // the visitor closes the page: the transaction is rolled back
		time.Sleep(50 * time.Millisecond)
		return nil
	}
	if _, err := e.srv.applyBackup(ctx, filepath.Join(tmp, "in.zip"), tmp); err == nil {
		t.Fatal("reported as restored")
	}
	intact(t, e, album, picture, int64(before))
}

func TestRestoreStoppedHalfway(t *testing.T) {
	e, album, picture, _ := restoreEnv(t)
	before, _ := e.st.Count(0)
	// stopped after the pictures were swapped, before the database was saved
	old := filepath.Join(e.dir, swapPrefix+"20260101-000000.000")
	os.Rename(filepath.Join(e.dir, "images"), old)
	os.MkdirAll(filepath.Join(e.dir, "images", "zz"), 0o755)
	if err := e.srv.FinishRestore(); err != nil {
		t.Fatal(err)
	}
	intact(t, e, album, picture, int64(before))
	if there(e.dir, "images", "zz") {
		t.Error("the pictures of the unfinished restore are still in use")
	}
	// stopped after the database was saved
	os.MkdirAll(filepath.Join(e.dir, "backups"), 0o755)
	os.MkdirAll(old, 0o755)
	e.st.SetSetting(swapDone, filepath.Base(old))
	if err := e.srv.FinishRestore(); err != nil {
		t.Fatal(err)
	}
	intact(t, e, album, picture, int64(before))
	if !there(e.dir, "backups", "before-restore-20260101-000000.000.db"+picturesOf) {
		t.Error("the pictures of before must be next to their copy")
	}
}

func TestSafetyCopyKeepsItsPictures(t *testing.T) {
	e, _, picture, backup := restoreEnv(t)
	for range keepPictures + 1 {
		if rr := upload(e, "/api/v1/restore", backup); rr.Code != 200 {
			t.Fatal(rr.Code, rr.Body)
		}
		time.Sleep(2 * time.Millisecond) // the name holds the time
		if m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*"+picturesOf)); len(m) == 1 && !there(m[0], picture[:2], picture) {
			t.Fatal("the picture of before the restore is gone")
		}
	}
	copies, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-restore-*.db"))
	folders, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*"+picturesOf))
	if len(copies) != keepPictures+1 || len(folders) != keepPictures {
		t.Errorf("%d copies and %d folders with pictures, want %d and %d", len(copies), len(folders), keepPictures+1, keepPictures)
	}
}

func TestBackupThatCannotBeRestoredIsNotMade(t *testing.T) {
	defer func(n int) { maxZipFiles = n }(maxZipFiles)
	if maxZipFiles < 500_000 {
		t.Errorf("room for %d files: 12,500 pictures must fit easily", maxZipFiles)
	}
	e, _, _, _ := restoreEnv(t)
	files := 2
	filepath.WalkDir(filepath.Join(e.dir, "images"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files++
		}
		return nil
	})
	maxZipFiles = files
	rr := e.do("POST", "/api/v1/export", nil, writeHdr)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	if rr := upload(e, "/api/v1/restore", rr.Body.Bytes()); rr.Code != 200 {
		t.Fatalf("what can be exported can be restored: %d %s", rr.Code, rr.Body)
	}
	maxZipFiles = files - 1
	if rr := e.do("POST", "/api/v1/export", nil, writeHdr); rr.Code != 422 || strings.HasPrefix(rr.Body.String(), "PK") {
		t.Fatalf("one too many: %d", rr.Code)
	}
}
