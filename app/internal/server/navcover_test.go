package server

import (
	"context"
	"fmt"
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
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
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
		"WebP original":      `{"name":"WebP original","coverArt":"ar-webp"}`,
		"WebP when resized":  `{"name":"WebP when resized","coverArt":"ar-resized"}`,
		"Only similar":       `{"name":"Only similar names","coverArt":"ar-wrong"}`,
		"Moby & Friends":     ``,
		"Moby":               `{"name":"Moby","coverArt":"ar-1"}`,
		"Earth, Wind & Fire": `{"name":"Earth, Wind & Fire"}`,
		"Earth":              `{"name":"Earth","coverArt":"ar-wrong"}`,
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
			case "ar-webp", "ar-resized", "ar-placeholder":
				if id := r.FormValue("id"); id == "ar-webp" && r.FormValue("square") == "true" || id == "ar-resized" && r.FormValue("size") == "" {
					w.Write(tinyPNG(t))
					return
				}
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
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

	play := func(name string) int64 {
		t.Helper()
		l := store.Listen{Artists: []string{name}, Track: "Tune", Album: "Record", TS: 100}
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		s.navidromeArtistPicture(context.Background(), l)
		id, _, ok := st.FirstArtist(l)
		if !ok {
			t.Fatalf("artist %q not found", name)
		}
		return id
	}
	for name, want := range map[string]bool{"椎名林檎": true, "Tyler, The Creator": true, "No picture": false, "WebP original": true, "WebP when resized": true, "Placeholder": false, "Only similar": false,
		"Moby & Friends": true, "Earth, Wind & Fire": false} {
		if got := st.Image("artist", play(name)) != ""; got != want {
			t.Errorf("%s: has picture %v, want %v", name, got, want)
		}
	}

	id, _, _ := st.FirstArtist(store.Listen{Artists: []string{"椎名林檎"}})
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
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

	s.recordPlay(players.Play{Artist: "椎名林檎", Title: "Tune", Album: "Record", CoverArt: "al-1", Start: time.Unix(100, 0)})
	s.Wait()

	l := store.Listen{Artists: []string{"椎名林檎"}, Track: "Tune", Album: "Record"}
	_, album, _, _, _ := st.FindNowPlaying(l)
	if st.Image("album", album) == "" {
		t.Error("no album cover after a play")
	}
	artist, _, _ := st.FirstArtist(l)
	if st.Image("artist", artist) == "" {
		t.Error("no artist picture after a play")
	}
}

func TestNavidromeArtistPictureFollowsScrobble(t *testing.T) {
	const mbid = "11111111-1111-1111-1111-111111111111"
	for _, c := range []struct {
		name, stored, played, search string
		mbids, split                 []string
	}{
		{name: "same MBID, other spelling", stored: "椎名林檎", played: "Sheena Ringo", search: "Sheena Ringo", mbids: []string{mbid}},
		{name: "split by the user", stored: "椎名林檎 & 宇多田ヒカル", played: "椎名林檎 & 宇多田ヒカル", search: "椎名林檎", split: []string{"椎名林檎", "宇多田ヒカル"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/rest/getCoverArt") {
					w.Write(tinyPNG(t))
					return
				}
				if q := r.FormValue("query"); q != c.search {
					t.Errorf("searched for %q, want %q", q, c.search)
				}
				w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"name":"` + c.search + `","coverArt":"ar-1"}]}}}`))
			}))
			defer nd.Close()
			dir := t.TempDir()
			st, err := store.Open(filepath.Join(dir, "t.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
			s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

			l := store.Listen{Artists: []string{c.stored}, ArtistMBIDs: c.mbids, Track: "Tune", Album: "Record", TS: 100}
			if _, _, err := st.AddListen(l); err != nil {
				t.Fatal(err)
			}
			want, _, _ := st.FirstArtist(l)
			if c.split != nil {
				ids, err := st.SplitArtist(want, c.split)
				if err != nil {
					t.Fatal(err)
				}
				want = ids[0]
			}
			l.Artists, l.TS = []string{c.played}, 5000
			if _, _, err := st.AddListen(l); err != nil {
				t.Fatal(err)
			}
			s.navidromeArtistPicture(context.Background(), l)
			if st.Image("artist", want) == "" {
				t.Error("no picture for the artist the play counts for")
			}
		})
	}
}

func TestNavidromeArtistPictureSearchFails(t *testing.T) {
	for name, fail := range map[string]func(http.ResponseWriter){
		"error status": func(w http.ResponseWriter) { w.WriteHeader(http.StatusInternalServerError) },
		"not JSON":     func(w http.ResponseWriter) { w.Write([]byte("<html>")) },
	} {
		t.Run(name, func(t *testing.T) {
			nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/rest/getCoverArt"):
					w.Write(tinyPNG(t))
				case r.FormValue("query") == "Earth, Wind & Fire":
					fail(w)
				default:
					w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"name":"Earth","coverArt":"ar-wrong"}]}}}`))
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
			s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
			s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}

			l := store.Listen{Artists: []string{"Earth, Wind & Fire"}, Track: "Tune", Album: "Record", TS: 100}
			if _, _, err := st.AddListen(l); err != nil {
				t.Fatal(err)
			}
			s.navidromeArtistPicture(context.Background(), l)
			if id, _, _ := st.FirstArtist(l); st.Image("artist", id) != "" {
				t.Error("got the picture of Earth after a failed search")
			}
		})
	}
}

// Navidrome can send covers as WebP, which Playtrail cannot read: it then asks for another form. Its placeholder is a WebP in every form.
func TestNavidromeAlbumCoverAsWebP(t *testing.T) {
	const webp = "RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"
	down := false
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", 500)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/rest/search3") {
			q := r.FormValue("query")
			if q == "Not there" {
				w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{}}}`))
				return
			}
			fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"name":%q,"artist":"Band","coverArt":%q}],"song":[{"title":"Tune","artist":"Band","album":%q,"albumId":"a","coverArt":%q}]}}}`, q, q, q, q)
			return
		}
		switch id := r.FormValue("id"); {
		case id == "Plain", id == "Resized" && r.FormValue("size") == "", id == "Original" && r.FormValue("square") == "true":
			w.Write(tinyPNG(t))
		default:
			w.Write([]byte(webp))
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
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log, Libraries: s.Libraries()}
	add := func(album string) (store.Listen, int64) {
		t.Helper()
		l := store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: album, TS: int64(100 * (len(album) + 1))}
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		_, id, _, _, _ := st.FindNowPlaying(l)
		return l, id
	}
	for album, want := range map[string]string{"Plain": "found", "Resized": "found", "Original": "found", "Placeholder": "none", "Not there": "none"} {
		l, id := add(album)
		got, err := s.Art.Suggest(t.Context(), "album", id)
		if err != nil || got.Libraries["navidrome"] != want || (len(got.Offers) == 1) != (want == "found") {
			t.Errorf("%s: suggestions %+v, %v; want %s", album, got, err, want)
		}
		s.navidromeCover(t.Context(), l, album) // the id Navidrome sends with a play
		if has := st.Image("album", id) != ""; has != (want == "found") {
			t.Errorf("%s: has a cover after a play: %v", album, has)
		}
	}
	down = true
	_, id := add("Plain")
	if got, _ := s.Art.Suggest(t.Context(), "album", id); got.Libraries["navidrome"] != "failed" || !got.Partly {
		t.Errorf("Navidrome is down: %+v", got)
	}
	artist, _, _ := st.FirstArtist(store.Listen{Artists: []string{"Band"}})
	if got, _ := s.Art.Suggest(t.Context(), "artist", artist); len(got.Libraries) != 0 {
		t.Errorf("Navidrome is not asked for artists: %+v", got)
	}
}
