package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/players"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

func curateEnv(t *testing.T) (*tenv, int64, int64) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := New(st, Config{DataDir: dir, Password: "test-password", LoginGate: true, TZ: time.UTC}, fstest.MapFS{"index.html": {Data: []byte("x")}}, log)
	s.Art = &artwork.Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Log: log}
	e := &tenv{t: t, dir: dir, st: st, h: s.Handler(), srv: s}
	e.login()
	if _, _, err := st.AddListen(store.Listen{Artists: []string{"Gorillaz, De La Soul"}, Track: "Tune", Album: "Record", TS: 100}); err != nil {
		t.Fatal(err)
	}
	albums, _ := st.ListSorted("album", "", "plays", 5, 0)
	artists, _ := st.ListSorted("artist", "", "plays", 5, 0)
	return e, albums[0].ID, artists[0].ID
}

func tinyPNG(t *testing.T) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func upload(e *tenv, path string, data []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "x.png")
	fw.Write(data)
	mw.Close()
	return e.do("POST", path, &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()})
}

type coverFixture []byte

func (pic coverFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(pic)), Request: r}, nil
}

func TestSetImageByUploadAndByLink(t *testing.T) {
	e, albumID, _ := curateEnv(t)
	path := "/api/v1/image/album/" + id64(albumID)
	if rr := upload(e, path, []byte("not a picture")); rr.Code != 400 {
		t.Fatalf("nonsense file: want 400, got %d", rr.Code)
	}
	if rr := upload(e, path, tinyPNG(t)); rr.Code != 200 {
		t.Fatalf("upload: %d %s", rr.Code, rr.Body)
	}
	if al, _ := e.st.GetAlbum(albumID); al.Image == "" {
		t.Fatal("album has no picture after upload")
	}
	e.srv.Art.ImageTransport = coverFixture(tinyPNG(t))
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	if rr := e.do("POST", path, strings.NewReader(`{"url":"https://covers.example/test.png"}`), hdr); rr.Code != 200 {
		t.Fatalf("link: %d %s", rr.Code, rr.Body)
	}
	if rr := e.do("POST", path, strings.NewReader(`{"url":"file:///etc/passwd"}`), hdr); rr.Code != 400 {
		t.Fatalf("file:// must be refused, got %d", rr.Code)
	}
}

func TestSplitAndMergeEndpoints(t *testing.T) {
	e, _, artistID := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	rr := e.do("POST", "/api/v1/artists/"+id64(artistID)+"/split", strings.NewReader(`{"names":["Gorillaz","De La Soul"]}`), hdr)
	if rr.Code != 200 {
		t.Fatalf("split: %d %s", rr.Code, rr.Body)
	}
	artists, _ := e.st.ListSorted("artist", "", "plays", 5, 0)
	if len(artists) != 2 {
		t.Fatalf("want 2 artists, got %d", len(artists))
	}
	rr = e.do("POST", "/api/v1/artists/"+id64(artists[0].ID)+"/merge", strings.NewReader(`{"into":`+id64(artists[1].ID)+`}`), hdr)
	if rr.Code != 200 {
		t.Fatalf("merge: %d %s", rr.Code, rr.Body)
	}
	if artists, _ = e.st.ListSorted("artist", "", "plays", 5, 0); len(artists) != 1 {
		t.Fatalf("want 1 artist after merge, got %d", len(artists))
	}
	if rr := e.do("POST", "/api/v1/artists/1/merge", strings.NewReader(`{"into":1}`), hdr); rr.Code != 400 {
		t.Fatalf("merging with itself: want 400, got %d", rr.Code)
	}
}

func id64(n int64) string { return strconv.FormatInt(n, 10) }

func TestImageFallsBackToSmallerSize(t *testing.T) {
	e, _, _ := curateEnv(t)
	id := "abcdef12-0000-0000-0000-000000000001"
	dir := filepath.Join(e.dir, "images", id[:2], id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "300x300.jpg"), []byte("jpg"), 0o644) // the source was only 500px: no 640/1000
	if rr := e.do("GET", "/img/"+id+"/640", nil, nil); rr.Code != 200 {
		t.Fatalf("640 requested, only 300 present: want 200, got %d", rr.Code)
	}
}

func TestRestoreKeepsSplitRules(t *testing.T) {
	e, _, artistID := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	if rr := e.do("POST", "/api/v1/artists/"+id64(artistID)+"/split", strings.NewReader(`{"names":["Gorillaz","De La Soul"]}`), hdr); rr.Code != 200 {
		t.Fatalf("split: %d", rr.Code)
	}
	backup := append([]byte(nil), e.do("POST", "/api/v1/export", nil, hdr).Body.Bytes()...)
	e.st.DB.Exec(`DELETE FROM artist_splits`)
	e.st.SetNow(1, 60) // points at a track that may not exist after a restore
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "b.zip")
	fw.Write(backup)
	mw.Close()
	if rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()}); rr.Code != 200 {
		t.Fatalf("restore: %d %s", rr.Code, rr.Body)
	}
	var n int
	e.st.DB.QueryRow(`SELECT count(*) FROM artist_splits`).Scan(&n)
	if n == 0 {
		t.Fatal("split rules were not restored")
	}
	if now, _ := e.st.Now(); now != nil {
		t.Fatal("'now playing' must be empty after a restore")
	}
}

func TestDeleteListenAndYearAndStreak(t *testing.T) {
	e, _, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1"}
	tracks, _ := e.st.ListSorted("track", "", "plays", 5, 0)
	if rr := e.do("DELETE", "/api/v1/listens/"+id64(tracks[0].ID)+"/100", nil, hdr); rr.Code != 200 {
		t.Fatalf("delete: %d %s", rr.Code, rr.Body)
	}
	if rr := e.do("DELETE", "/api/v1/listens/"+id64(tracks[0].ID)+"/100", nil, hdr); rr.Code != 404 {
		t.Fatalf("second time: want 404, got %d", rr.Code)
	}
	now := time.Now().Unix()
	for _, d := range []int64{0, 1, 2, 5} { // today, yesterday, the day before, and a gap
		e.st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "New", Album: "Record", TS: now - d*86400})
	}
	rr := e.do("GET", "/api/v1/home", nil, nil)
	var home struct{ Streak, BestStreak int }
	json.Unmarshal(rr.Body.Bytes(), &home)
	if home.Streak != 3 || home.BestStreak != 3 {
		t.Fatalf("want streak 3, got %+v (%s)", home, rr.Body)
	}
	rr = e.do("GET", "/api/v1/year", nil, nil)
	var y struct {
		Total int
		Years []int
	}
	json.Unmarshal(rr.Body.Bytes(), &y)
	if rr.Code != 200 || y.Total < 4 || len(y.Years) == 0 {
		t.Fatalf("year overview: %d %s", rr.Code, rr.Body)
	}
}

func TestBestStreakCountsOldDays(t *testing.T) {
	s := &Server{Cfg: Config{TZ: time.UTC}}
	now := time.Now().UTC()
	var ts []int64
	for i := 0; i < 5; i++ { // five days in a row, over 3 years ago
		ts = append(ts, now.AddDate(-3, 0, -i).Unix())
	}
	ts = append(ts, now.Unix()) // and today
	if cur, best := s.streaks(ts); cur != 1 || best != 5 {
		t.Fatalf("current=%d best=%d, want 1 and 5", cur, best)
	}
}

func TestIsRelayName(t *testing.T) {
	for in, want := range map[string]bool{"multi-scrobbler": true, "Multi Scrobbler": true, "Sonora": false, "Navidrome": false} {
		if isRelayName(in) != want {
			t.Errorf("%q: want %v", in, want)
		}
	}
}

func TestPollAndNavidromeScrobbleCountOnce(t *testing.T) {
	e := newEnv(t)
	start := time.Now().Add(-10 * time.Minute)
	e.srv.recordPlay(players.Play{Artist: "Michael Jackson", Title: "Breaking News", Album: "Michael", Player: "Arpeggi", Start: start, Duration: 250})
	l := store.Listen{Artists: []string{"Michael Jackson"}, Track: "Breaking News", Album: "Michael", Client: "Navidrome", Duration: 250, TS: start.Add(250 * time.Second).Unix()}
	if ok, err := e.st.AddListenNear(l, dupWindow(l.Duration)); err != nil || ok {
		t.Fatalf("second route must be a duplicate: ok=%v err=%v", ok, err)
	}
	if c, _ := e.st.Count(0); c != 1 {
		t.Fatalf("want 1 listen, got %d", c)
	}
}

func TestSplitArtistsFeat(t *testing.T) {
	for in, want := range map[string]int{"Michael Jackson feat. 50 Cent": 2, "A ft. B; C": 3, "Solo": 1, "A · B": 2} {
		if got := textnorm.SplitArtists(in); len(got) != want {
			t.Errorf("%q -> %v, want %d", in, got, want)
		}
	}
}

func TestRestoreBringsReleaseYearsAlong(t *testing.T) {
	e, albumID, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	e.st.SetAlbumYear(albumID, 1999)
	backup := append([]byte(nil), e.do("POST", "/api/v1/export", nil, hdr).Body.Bytes()...)
	e.st.SetAlbumYear(albumID, 2020)                                                                     // changed after the back-up
	later := store.Listen{Artists: []string{"Band"}, Track: "Later", Album: "After the backup", TS: 200} // an album the back-up doesn't have
	e.st.AddListen(later)
	_, laterID, _, _, _ := e.st.FindNowPlaying(later)
	e.st.SetAlbumYear(laterID, 1950)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "b.zip")
	fw.Write(backup)
	mw.Close()
	if rr := e.do("POST", "/api/v1/restore", &buf, map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()}); rr.Code != 200 {
		t.Fatalf("restore: %d %s", rr.Code, rr.Body)
	}
	var y, n int
	e.st.DB.QueryRow(`SELECT year FROM album_years WHERE album_id=?`, albumID).Scan(&y)
	e.st.DB.QueryRow(`SELECT count(*) FROM album_years`).Scan(&n)
	if y != 1999 || n != 1 {
		t.Fatalf("after restore: year %d, rows %d (want the back-up's years only)", y, n)
	}
}

func TestPollSplitsListedArtists(t *testing.T) {
	e := newEnv(t)
	e.srv.recordPlay(players.Play{Artist: "North, South", Artists: []string{"North", "South"}, Title: "Tune", Album: "Record", Start: time.Now().Add(-time.Hour), Duration: 200})
	var n, whole int
	e.st.DB.QueryRow(`SELECT count(*), coalesce(sum(name LIKE '%,%'),0) FROM artists`).Scan(&n, &whole)
	if n != 2 || whole != 0 {
		t.Fatalf("%d artists, %d with a comma; want North and South", n, whole)
	}
}

func TestSplitStoredCredits(t *testing.T) {
	e := newEnv(t)
	ts := int64(1000)
	add := func(track, album string, artists ...string) {
		t.Helper()
		ts += 1000
		if _, _, err := e.st.AddListen(store.Listen{Artists: artists, Exact: true, Track: track, Album: album, AlbumMBID: "id-" + album, TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
	id := func(name string) (id int64) {
		e.st.DB.QueryRow(`SELECT id FROM artists WHERE name=?`, name).Scan(&id)
		return id
	}
	add("S", "S", "South")              // the older of the two, yet North stays the main artist of what they share
	add("One", "Joint", "North, South") // stored as one, then the two apart on the same album
	add("Two", "Joint", "North", "South")
	add("One", "Joint", "North", "South")
	add("Yonkers", "Solo", "Tyler, The Creator")
	add("Pair", "Pair", "Tyler", "The Creator") // even so, "A, The B" stays one act
	add("Loose", "Loose", "East, West")         // only known on their own: no proof for what is stored
	add("E", "E", "East")
	add("W", "W", "West")
	add("Mine", "Mine", "Red, Blue") // the user merged another spelling into this one
	add("Mine 2", "Mine", "Red + Blue")
	add("RB", "RB", "Red", "Blue")
	if err := e.st.MergeArtists(id("Red + Blue"), id("Red, Blue")); err != nil {
		t.Fatal(err)
	}
	add("Typed", "Typed", "Duo") // the user typed this name
	if err := e.st.Rename("artist", id("Duo"), "Up, Down"); err != nil {
		t.Fatal(err)
	}
	add("UD", "UD", "Up", "Down")

	copies := func() []string {
		m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-artist-split-*.db"))
		return m
	}
	os.WriteFile(filepath.Join(e.dir, "backups"), nil, 0o644) // no copy possible: nothing may change
	e.srv.SplitStoredCredits()
	if id("North, South") == 0 {
		t.Fatal("split without a copy")
	}
	os.Remove(filepath.Join(e.dir, "backups"))

	before, _ := e.st.Count(0)
	e.srv.SplitStoredCredits()
	if id("North, South") != 0 {
		t.Error("North, South is still one artist")
	}
	for _, n := range []string{"Tyler, The Creator", "East, West", "Red, Blue", "Up, Down"} {
		if id(n) == 0 {
			t.Errorf("%s must stay whole", n)
		}
	}
	if after, _ := e.st.Count(0); after != before {
		t.Errorf("%d listens, was %d", after, before)
	}
	var album int64
	e.st.DB.QueryRow(`SELECT id FROM albums WHERE title='Joint'`).Scan(&album)
	al, err := e.st.GetAlbum(album)
	if err != nil || len(al.Artists) != 2 || al.Artists[0].Title != "North" || al.Artists[1].Title != "South" || al.Plays != 3 {
		t.Errorf("album: %+v, %v; want North, South and 3 plays", al, err)
	}
	var primary int
	e.st.DB.QueryRow(`SELECT count(*) FROM track_artists x JOIN tracks t ON t.id=x.track_id WHERE t.title='One' AND x.is_primary=1 AND x.artist_id=?`, id("North")).Scan(&primary)
	if primary != 1 {
		t.Error("North must be the main artist of One")
	}

	// the copy holds the old state, and does not split again when it is put back
	if len(copies()) != 1 {
		t.Fatalf("copies: %q", copies())
	}
	old, err := store.Open(copies()[0])
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	srv := New(old, Config{DataDir: t.TempDir()}, nil, e.srv.Log)
	srv.SplitStoredCredits()
	var kept int
	old.DB.QueryRow(`SELECT count(*) FROM artists WHERE name='North, South'`).Scan(&kept)
	if kept != 1 {
		t.Error("the copy must keep North, South, also after a start")
	}
	add("Late", "Late", "Later, Than")
	add("Late 2", "Late", "Later", "Than")
	e.srv.SplitStoredCredits()
	if len(copies()) != 1 || id("Later, Than") == 0 {
		t.Error("it must run only once")
	}
}
