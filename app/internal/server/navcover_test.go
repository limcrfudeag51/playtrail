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
	"playtrail/internal/players"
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
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}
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

func TestNavidromeArtistPicture(t *testing.T) {
	var searches atomic.Int32
	artists := map[string]string{
		"椎名林檎":               `{"name":"椎名林檎 tribute","coverArt":"ar-wrong"},{"name":"椎名林檎","coverArt":"ar-1"}`,
		"Tyler, The Creator": `{"name":"Tyler","coverArt":"ar-wrong"},{"name":"Tyler, The Creator","coverArt":"ar-2"}`,
		"No picture":         `{"name":"No picture"}`,
		"Placeholder":        `{"name":"Placeholder","coverArt":"ar-placeholder"}`,
		"Only similar":       `{"name":"Only similar names","coverArt":"ar-wrong"}`,
	}
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/search3"):
			searches.Add(1)
			w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[` + artists[r.FormValue("query")] + `]}}}`))
		case strings.HasSuffix(r.URL.Path, "/rest/getCoverArt"):
			switch r.FormValue("id") {
			case "ar-1", "ar-2":
				w.Write(tinyPNG(t))
			case "ar-placeholder":
				w.Write([]byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"))
			default:
				t.Errorf("downloaded %q", r.FormValue("id"))
			}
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
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

	play := func(name string) int64 {
		t.Helper()
		l := store.Listen{Artists: []string{name}, Track: "Tune", Album: "Record", TS: 100}
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		s.navidromeArtistPicture(context.Background(), l)
		id, ok := st.ArtistID(name)
		if !ok {
			t.Fatalf("artist %q not found", name)
		}
		return id
	}
	for name, want := range map[string]bool{"椎名林檎": true, "Tyler, The Creator": true, "No picture": false, "Placeholder": false, "Only similar": false} {
		if got := st.Image("artist", play(name)) != ""; got != want {
			t.Errorf("%s: has picture %v, want %v", name, got, want)
		}
	}

	id, _ := st.ArtistID("椎名林檎")
	st.SetImage("artist", id, "chosen")
	n := searches.Load()
	play("椎名林檎")
	if img := st.Image("artist", id); img != "chosen" || searches.Load() != n {
		t.Errorf("image %q after %d more searches, want the existing picture left alone", img, searches.Load()-n)
	}
}

func TestNavidromePlayFetchesCoverAndArtistPicture(t *testing.T) {
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/rest/getCoverArt"):
			w.Write(tinyPNG(t))
		case strings.HasSuffix(r.URL.Path, "/rest/search3"):
			w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"name":"椎名林檎","coverArt":"ar-1"}]}}}`))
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
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

	s.recordPlay(players.Play{Artist: "椎名林檎", Title: "Tune", Album: "Record", CoverArt: "al-1", Start: time.Unix(100, 0)})
	s.Wait()

	_, album, _, _, _ := st.FindNowPlaying(store.Listen{Artists: []string{"椎名林檎"}, Track: "Tune", Album: "Record"})
	if st.Image("album", album) == "" {
		t.Error("no album cover after a play")
	}
	artist, _ := st.ArtistID("椎名林檎")
	if st.Image("artist", artist) == "" {
		t.Error("no artist picture after a play")
	}
}
