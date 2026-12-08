package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

func TestNavidromeCoverWins(t *testing.T) {
	var covers atomic.Int32
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getCoverArt"):
			covers.Add(1)
			w.Write(tinyPNG(t))
		case strings.HasSuffix(r.URL.Path, "/rest/search3"):
			w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"song":[
				{"title":"Tune","artist":"Someone else","coverArt":"al-wrong"},
				{"title":"Tune","artist":"Gorillaz","coverArt":"al-2"}]}}}`))
		default:
			http.NotFound(w, r)
		}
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
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), HC: http.DefaultClient, Log: log}
	l := store.Listen{Artists: []string{"Gorillaz"}, Track: "Tune", Album: "Record", TS: 100}
	if _, _, err := st.AddListen(l); err != nil {
		t.Fatal(err)
	}
	_, album, _, _, _ := st.FindNowPlaying(l)
	st.SetImage("album", album, "found-online")

	s.navidromeCover(context.Background(), l, "al-1") // a play from the now-playing list brings its cover id
	if img := st.Image("album", album); img == "" || img == "found-online" || covers.Load() != 1 {
		t.Fatalf("image %q after %d downloads, want the Navidrome cover", img, covers.Load())
	}
	s.navidromeCover(context.Background(), l, "al-1")
	if covers.Load() != 1 {
		t.Fatalf("same cover downloaded again (%d)", covers.Load())
	}
	s.navidromeCover(context.Background(), l, "") // a scrobble without id: the album already has its Navidrome cover, no search
	if covers.Load() != 1 {
		t.Fatalf("searched and downloaded again (%d) for an album that already has its Navidrome cover", covers.Load())
	}
	st.SetSetting(store.NavidromeCoverKey(album), "") // an album without a Navidrome cover yet
	s.navidromeCover(context.Background(), l, "")     // a scrobble without id: look the song up
	if got := st.Setting(store.NavidromeCoverKey(album), ""); got != "al-2" || covers.Load() != 2 {
		t.Fatalf("cover id %q after %d downloads, want al-2 from the matching artist", got, covers.Load())
	}
}
