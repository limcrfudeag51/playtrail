package server

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

// A cover from Navidrome is stored at 640 pixels, also when someone picks it, and one stored at 300 before is fetched again once.
func TestNavidromeCoverIsLarge(t *testing.T) {
	var covers atomic.Int32
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/rest/search3") {
			w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"name":"Record","artist":"Band","coverArt":"al-1"}]}}}`))
			return
		}
		covers.Add(1)
		side := 1000
		if n, _ := strconv.Atoi(r.FormValue("size")); n > 0 {
			side = min(side, n)
		}
		png.Encode(w, image.NewRGBA(image.Rect(0, 0, side, side)))
	}))
	defer nd.Close()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalNavidrome: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log, Library: s.Library()}
	l := store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 100}
	if _, _, err := st.AddListen(l); err != nil {
		t.Fatal(err)
	}
	_, album, _, _, _ := st.FindNowPlaying(l)
	width := func(id string) int {
		t.Helper()
		raw, err := os.ReadFile(imageFile(dir, id, 640))
		if err != nil {
			t.Fatal(err)
		}
		c, err := jpeg.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return c.Width
	}

	found, err := s.Art.Suggest(t.Context(), "album", album)
	if err != nil || len(found.Offers) != 1 {
		t.Fatalf("suggestions: %+v %v", found, err)
	}
	picked, err := s.Art.Accept(t.Context(), "album", album, found.Offers[0].ID)
	if err != nil || width(picked) != 640 {
		t.Fatalf("picked cover: %v, %d pixels", err, width(picked))
	}

	var small bytes.Buffer
	png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 300, 300)))
	old, err := s.Art.FromBytes(small.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	st.SetImage("album", album, old)
	st.SetSetting(store.NavidromeCoverKey(album), "al-1")
	covers.Store(0)
	s.navidromeCover(t.Context(), l, "al-1")
	if w := width(st.Image("album", album)); w != 640 {
		t.Fatalf("the cover from before is %d pixels after a play, want 640", w)
	}
	s.navidromeCover(t.Context(), l, "al-1")
	if covers.Load() != 1 {
		t.Fatalf("downloaded %d times, want once", covers.Load())
	}
}
