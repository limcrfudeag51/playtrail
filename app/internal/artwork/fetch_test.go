package artwork

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

func testJPEG(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 800, 700))
	for x := 0; x < 800; x++ {
		for y := 0; y < 700; y++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFetcherSavesAlbumCover(t *testing.T) {
	pic := testJPEG(t)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/album":
			fmt.Fprint(w, `{"data":[{"title":"First Test","cover_xl":"https://covers.example/pic.jpg"}]}`)
		case "/search/artist":
			fmt.Fprint(w, `{"data":[{"name":"Someone else","picture_xl":"x"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, _, err := st.AddListen(store.Listen{Track: "Now on", Album: "First test", Artists: []string{"Test Band"}, TS: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	hc := srv.Client()
	f := &Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Gate: egress.Open{}, ImageTransport: imageFixture(pic), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: Sources(map[string]bool{"deezer": true}, Endpoints{Deezer: srv.URL}, hc)}

	if _, n := f.round(t.Context(), 10); n != 1 {
		t.Fatalf("want 1 saved picture, got %d", n)
	}
	// the album is filled; the artist (other name on Deezer) stays empty and is marked
	if m, _ := st.MissingImages("album", 10); len(m) != 0 {
		t.Fatal("album still has no picture")
	}
	if m, _ := st.MissingImages("artist", 10); len(m) != 0 {
		t.Fatal("failed artist should have been marked (no retry)")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "images", "*", "*", "*.jpg"))
	if len(files) != len(Sizes) {
		t.Fatalf("want %d sizes, got %d", len(Sizes), len(files))
	}
	if _, err := os.Stat(files[0]); err != nil {
		t.Fatal(err)
	}
}

func TestThumbnailsRejectsGarbage(t *testing.T) {
	if _, err := Thumbnails([]byte("not a picture")); err == nil {
		t.Fatal("want an error")
	}
}

func TestSameIgnoresSuffixes(t *testing.T) {
	for _, c := range [][2]string{{"Hot N Cold", "Hot N Cold - Single"}, {"One of the Boys", "One Of The Boys (Deluxe Edition)"}, {"Hot N Cold", "Hot 'n' Cold - EP"}, {"André van Duin", "Andre Van Duin"}, {"The Jackson 5", "Jackson 5"}, {"Château Flight", "Chateau Flight"}} {
		if !same(c[0], c[1]) {
			t.Errorf("%q must equal %q", c[0], c[1])
		}
	}
	if same("Hot N Cold", "Hot Fuss") || same("Hot N Cold", "Hot N Cold (Hardstyle Trap Remix)") || same("", "") {
		t.Error("different or empty names must not match")
	}
}

func TestSpotifyFindsAlbumAndArtist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if u, p, ok := r.BasicAuth(); !ok || u != "id" || p != "secret" {
				http.Error(w, "nee", 401)
				return
			}
			fmt.Fprint(w, `{"access_token":"tok","expires_in":3600}`)
		case "/v1/search":
			if r.Header.Get("Authorization") != "Bearer tok" {
				http.Error(w, "nee", 401)
				return
			}
			if r.URL.Query().Get("type") == "album" {
				fmt.Fprint(w, `{"albums":{"items":[{"name":"Other","images":[{"url":"X"}]},{"name":"Hot N Cold - Single","images":[{"url":"https://img/large"},{"url":"https://img/small"}]}]}}`)
			} else {
				fmt.Fprint(w, `{"artists":{"items":[{"name":"Katy Perry","images":[{"url":"https://img/katy"}]}]}}`)
			}
		}
	}))
	defer srv.Close()
	sp := &spotify{ep: Endpoints{SpotifyAPI: srv.URL + "/v1", SpotifyAuth: srv.URL + "/token", SpotifyID: "id", SpotifySecret: "secret"}, hc: srv.Client()}
	if u, err := sp.Find(t.Context(), "album", store.Missing{Name: "Hot N Cold", Artist: "Katy Perry"}); err != nil || u != "https://img/large" {
		t.Fatalf("album: %q %v", u, err)
	}
	if u, err := sp.Find(t.Context(), "artist", store.Missing{Name: "Katy Perry"}); err != nil || u != "https://img/katy" {
		t.Fatalf("artist: %q %v", u, err)
	}
	bad := &spotify{ep: sp.ep, hc: srv.Client()}
	bad.ep.SpotifySecret = "wrong"
	if _, err := bad.Find(t.Context(), "artist", store.Missing{Name: "x"}); err == nil {
		t.Fatal("wrong keys must give an error")
	}
}

func TestITunesFindsBiggerCover(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[{"collectionName":"Something else","artworkUrl100":"a/100x100bb.jpg"},{"collectionName":"Hot N Cold - Single","artworkUrl100":"https://x/100x100bb.jpg"}]}`)
	}))
	defer srv.Close()
	it := &itunes{base: srv.URL, hc: srv.Client()}
	u, err := it.Find(t.Context(), "album", store.Missing{Name: "Hot N Cold", Artist: "Katy Perry"})
	if err != nil || u != "https://x/1000x1000bb.jpg" {
		t.Fatalf("%q %v", u, err)
	}
	if u, _ := it.Find(t.Context(), "artist", store.Missing{Name: "Katy Perry"}); u != "" {
		t.Fatal("iTunes has no artist pictures")
	}
}

func TestFromURLBlocksSSRFTargets(t *testing.T) {
	f := &Fetcher{Dir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, bad := range []string{
		"http://127.0.0.1:8080/a.png",
		"http://169.254.169.254/latest/meta-data/",
		"http://192.168.1.10/cover.jpg",
		"http://localhost/cover.jpg",
		"http://[::1]/cover.jpg",
		"http://user:pass@example.com/a.jpg",
	} {
		if _, err := f.FromURL(t.Context(), bad); err == nil {
			t.Errorf("FromURL(%q) must fail", bad)
		}
	}
}

func TestDeezerFallsBackToPlainQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "Katy Perry Hot N Cold" {
			fmt.Fprint(w, `{"data":[{"title":"Hot N Cold","cover_xl":"https://c/1"}]}`)
			return
		}
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer srv.Close()
	u, err := (&deezer{base: srv.URL, hc: srv.Client()}).Find(t.Context(), "album", store.Missing{Name: "Hot N Cold", Artist: "Katy Perry"})
	if err != nil || u != "https://c/1" {
		t.Fatalf("%q %v", u, err)
	}
}

func TestMusicBrainzBlockedPausesLookups(t *testing.T) {
	noGaps(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "nee", 503) }))
	defer srv.Close()
	c := &caa{ep: Endpoints{MusicBrainz: srv.URL, CAA: srv.URL}, hc: srv.Client(), mbs: true}
	m := store.Missing{Name: "X", Artist: "Y"}
	c.Find(t.Context(), "album", m)
	c.Find(t.Context(), "album", m)
	if calls != asks {
		t.Fatalf("MusicBrainz must be left alone after it answered 503 %d times, requests: %d", asks, calls)
	}
}

func TestRepairBrokenClearsReferencesWithoutFiles(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.AddListen(store.Listen{Track: "Track", Album: "Record", Artists: []string{"Band"}, TS: time.Now().Unix()})
	var albumID int64
	st.DB.QueryRow(`SELECT id FROM albums LIMIT 1`).Scan(&albumID)
	st.SetImage("album", albumID, "ab123456-0000-0000-0000-000000000000") // refers to a file that does not exist
	f := &Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if n := f.RepairBroken(); n != 1 {
		t.Fatalf("want 1 repaired, got %d", n)
	}
	if m, _ := st.MissingImages("album", 10); len(m) != 1 {
		t.Fatal("album must count as missing again")
	}
}

func TestArtistOK(t *testing.T) {
	if artistOK("Katy Perry", "The Dark Triad") || !artistOK("Katy Perry", "Katy Perry") || !artistOK("Michael Jackson, 50 Cent", "Michael Jackson") || !artistOK("", "x") {
		t.Fatal("artistOK mismatch")
	}
}

func TestSuspectAlbums(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.AddListen(store.Listen{Track: "Hot N Cold", Artists: []string{"Katy Perry"}, TS: time.Now().Unix()})
	st.AddListen(store.Listen{Track: "Track", Album: "Record", Artists: []string{"Band"}, TS: time.Now().Unix() + 1})
	st.DB.Exec(`UPDATE albums SET image='x'`)
	ids, err := st.SuspectAlbums()
	if err != nil || len(ids) != 1 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
}

func TestIsPublicIP(t *testing.T) {
	for ip, want := range map[string]bool{"8.8.8.8": true, "2606:4700::1111": true, "0.0.0.1": false, "127.0.0.1": false, "10.0.0.1": false, "100.64.0.1": false, "198.18.0.1": false, "240.0.0.1": false, "64:ff9b::a00:1": false, "::1": false, "::ffff:10.0.0.1": false} {
		if got := IsPublicIP(net.ParseIP(ip)); got != want {
			t.Errorf("%s: got %v", ip, got)
		}
	}
}

func TestHugePictureIsRefused(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	copy(raw[16:24], []byte{0, 0, 0xC3, 0x50, 0, 0, 0xC3, 0x50}) // says it is 50000 x 50000
	binary.BigEndian.PutUint32(raw[29:33], crc32.ChecksumIEEE(raw[12:29]))
	if _, err := Thumbnails(raw); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("got %v", err)
	}
}

func TestNothingIsSavedAfterARestore(t *testing.T) {
	f := &Fetcher{Dir: t.TempDir()}
	ctx := f.pin(context.Background())
	f.Replacing()()
	if done, ok, err := f.link(ctx, question{}, "album", store.Missing{ID: 1}, testJPEG(t)); !done || ok || err != nil {
		t.Fatalf("done=%v ok=%v err=%v", done, ok, err)
	}
}

// What someone looks at now goes before the rest of the queue.
func TestWantedGoesFirst(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i, name := range []string{"Old one", "Second", "Third", "Newest"} {
		if _, _, err := st.AddListen(store.Listen{Track: "Song", Album: name + " album", Artists: []string{name}, TS: int64(1700000000 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("q"))
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer srv.Close()
	f := &Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Gate: egress.Open{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: Sources(map[string]bool{"deezer": true}, Endpoints{Deezer: srv.URL}, srv.Client())}
	f.Want("artist", 1)
	if !f.kicked() {
		t.Error("the queue did not wake up")
	}
	<-f.kicks()
	if f.Want("artist", 1); f.kicked() {
		t.Error("asking for the same one again woke the queue up")
	}
	f.round(t.Context(), 10)
	if len(asked) == 0 || asked[0] != "/search/artist Old one" {
		t.Fatalf("asked %q", asked)
	}
	n := 0
	for _, a := range asked {
		if a == "/search/artist Old one" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("looked %d times for the same artist", n)
	}
	if id, err := f.Lookup(t.Context(), "artist", "Nobody", ""); id != "" || err != nil {
		t.Errorf("a miss: %q %v", id, err)
	}
	srv.Close()
	if _, err := f.Lookup(t.Context(), "artist", "Nobody", ""); err == nil {
		t.Error("a source that does not answer is no miss")
	}
}
