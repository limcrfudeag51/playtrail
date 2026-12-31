package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestOldSafetyCopiesGo(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.dir, "backups")
	now := time.Now()
	name := func(why string, ago time.Duration) string {
		return "before-" + why + "-" + now.Add(-ago).Format(copyStamp) + ".db"
	}
	day := 24 * time.Hour
	keep := []string{name("merge", day), name("restore", 2*day), "my-own-copy.db", "before-merge-notes.db"}
	files := append(slices.Clone(keep), name("merge", 5*day), name("restore", 6*day), name("merge", 40*day), name("artist-split", 50*day))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{".tmp-export-1", ".tmp-restore-2", "images.prev-x"} {
		os.MkdirAll(filepath.Join(e.dir, d), 0o755)
	}
	e.srv.Tidy()
	left := func() (out []string) {
		fs, _ := os.ReadDir(dir)
		for _, f := range fs {
			out = append(out, f.Name())
		}
		return out
	}
	want := slices.Sorted(slices.Values(append(slices.Clone(keep), name("merge", 5*day)))) // the newest three, and what is not ours
	if got := left(); !slices.Equal(got, want) {
		t.Fatalf("left %v, want %v", got, want)
	}
	for d, there := range map[string]bool{".tmp-export-1": false, ".tmp-restore-2": false, "images.prev-x": true} {
		if _, err := os.Stat(filepath.Join(e.dir, d)); (err == nil) != there {
			t.Errorf("%s: there=%v, want %v", d, err == nil, there)
		}
	}
	if _, err := e.srv.safetyCopy("merge"); err != nil {
		t.Fatal(err)
	}
	if got := left(); len(got) != 5 || slices.Contains(got, name("merge", 5*day)) {
		t.Fatalf("after a new copy: %v", got)
	}
	e.srv.tidyCopies(now.Add(31 * day)) // a month without anything new: nothing of the old data stays
	if got := left(); !slices.Equal(got, []string{"before-merge-notes.db", "my-own-copy.db"}) {
		t.Fatalf("a month later: %v", got)
	}
}
