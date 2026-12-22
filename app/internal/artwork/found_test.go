package artwork

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// duringLookup runs something while the picture (or year) of an album is being looked up.
type duringLookup struct {
	do  func()
	url string
}

func (duringLookup) ID() string { return "test" }
func (d duringLookup) Find(_ context.Context, kind string, _ store.Missing) (string, error) {
	if kind == "album" {
		d.do()
		return d.url, nil
	}
	return "", nil
}
func (d duringLookup) Year(context.Context, store.Missing) (int, error) { d.do(); return 1999, nil }

func foundEnv(t *testing.T, url string, during func(st *store.Store, album int64)) (*store.Store, *Fetcher, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	l := store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Hits"}
	if err := st.AddUnplayed(l); err != nil {
		t.Fatal(err)
	}
	_, album, _, _, _ := st.FindNowPlaying(l)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	f := &Fetcher{Store: st, Dir: t.TempDir(), Gate: egress.Open{}, ImageTransport: imageFixture(pic.Bytes()), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: []Source{duringLookup{func() { during(st, album) }, url}}}
	return st, f, album
}

// replaceAlbum takes the skipped album away; another one with the same title gets its id.
func replaceAlbum(st *store.Store, _ int64) {
	st.DB.Exec(`UPDATE unplayed SET at=0`)
	st.DropUnplayed("")
	st.AddUnplayed(store.Listen{Artists: []string{"Other"}, Track: "Song", Album: "Hits"})
}

const testCover = "https://covers.example/a.png"

func TestFoundCoverKeepsChosenOne(t *testing.T) {
	st, f, album := foundEnv(t, testCover, func(st *store.Store, album int64) { st.SetImage("album", album, "chosen") })
	f.round(t.Context(), 50)
	if got := st.Image("album", album); got != "chosen" {
		t.Fatalf("the round replaced a cover chosen meanwhile: %q", got)
	}
	if left, _ := os.ReadDir(f.Dir); len(left) > 0 {
		if files, _ := os.ReadDir(filepath.Join(f.Dir, left[0].Name())); len(files) > 0 {
			t.Fatal("the unused picture was left behind")
		}
	}
}

func TestFoundCoverNotForReusedID(t *testing.T) {
	st, f, album := foundEnv(t, testCover, replaceAlbum)
	f.round(t.Context(), 50)
	if a, err := st.GetAlbum(album); err != nil || a.Artists[0].Title != "Other" || a.Image != "" {
		t.Fatalf("the cover landed on another album: %+v %v", a, err)
	}
}

func TestMissAndYearNotForReusedID(t *testing.T) {
	st, f, _ := foundEnv(t, "", replaceAlbum)
	f.round(t.Context(), 50)
	if m, _ := st.MissingImages("album", 50); len(m) != 1 {
		t.Fatal("a miss for the removed album keeps the new one from being searched")
	}
	st, f, _ = foundEnv(t, "", replaceAlbum)
	f.yearRound(t.Context(), 1)
	if y, _ := st.MissingYears(50); len(y) != 1 {
		t.Fatal("the year of the removed album landed on the new one")
	}
}

func TestSearchAgainReplacesCover(t *testing.T) {
	st, f, album := foundEnv(t, testCover, func(*store.Store, int64) {})
	st.SetImage("album", album, "old")
	if ok, err := f.Refresh(t.Context(), "album", album); !ok || err != nil || st.Image("album", album) == "old" {
		t.Fatalf("search again must replace the cover: %v %v", ok, err)
	}
}
