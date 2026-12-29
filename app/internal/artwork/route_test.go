package artwork

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestMatchingNames(t *testing.T) {
	for _, c := range []struct {
		want, got string
		ok        bool
	}{
		{"Beyonce", "Beyoncé", true}, {"ACDC", "AC/DC", true}, {"Tyler The Creator", "Tyler, The Creator", true}, {"Pink", "P!nk", true},
		{"Simon and Garfunkel", "Simon & Garfunkel", true}, {"Florence and the Machine", "Florence + the Machine", true}, {"Kanye West", "JAY-Z & Kanye West", true},
		{"Prince", "Prince and the Revolution", true}, {"Drake", "Future & Drake", true},
		{"Air", "Airbourne", false}, {"Airbourne", "Air", false}, {"Yes", "Yes Sir Boss", false}, {"Katy Perry", "Various Artists", false}, {"!!!", "???", false},
	} {
		if artistOK(c.want, c.got) != c.ok {
			t.Errorf("artist %q / %q: want %v", c.want, c.got, c.ok)
		}
	}
	for _, c := range []struct {
		want, got string
		ok        bool
	}{
		{"÷", "÷", true}, {"÷", "+", false}, {"Love & Hate", "Love and Hate", true}, {"Something - Remastered 2009", "Something", true},
		{"Get Lucky", "Get Lucky (feat. Pharrell Williams and Nile Rodgers)", true}, {"Awesome Mix Vol. 1", "Awesome Mix Volume 1", true},
		{"1989 (Taylor's Version)", "1989", false}, {"Creep", "Creep (Acoustic Version)", false}, {"Creep", "Creep (Live)", false},
	} {
		if same(c.want, c.got) != c.ok {
			t.Errorf("title %q / %q: want %v", c.want, c.got, c.ok)
		}
	}
	for _, title := range []string{"DJ-Kicks: Four Tet", "Four Tet DJ-Kicks", "DJ-Kicks (Caribou)", "DJ-Kicks the Exclusives"} {
		m := store.Missing{Name: "DJ-Kicks", Artist: "Four Tet"}
		got := Match(m, 1, func(int) (string, string) { return title, "Four Tet" })
		if want := strings.Contains(title, "Four Tet"); (len(got) == 1) != want {
			t.Errorf("album %q: want %v", title, want)
		}
	}
}

func TestMatchPrefersTheExactEdition(t *testing.T) {
	titles := []string{"Rumours (Super Deluxe)", "Rumours"}
	by := func(i int) (string, string) { return titles[i], "Fleetwood Mac" }
	if got := Match(store.Missing{Name: "Rumours", Artist: "Fleetwood Mac"}, 2, by); len(got) != 1 || got[0] != 1 {
		t.Fatalf("got %v", got)
	}
	if got := Match(store.Missing{Name: "Rumours"}, 2, by); len(got) != 0 {
		t.Fatal("a title alone must not match")
	}
}

// web answers by path; what it does not know is a 404. Pictures are asked with HEAD.
func web(t *testing.T, answer func(path, query string) string) (*http.Client, string) {
	t.Helper()
	noGaps(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if a := answer(r.URL.Path, q.Get("query")+q.Get("term")+q.Get("q")); a != "" {
			fmt.Fprint(w, a)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.Client(), srv.URL
}

func TestOtherEditionWhenThisOneHasNoCover(t *testing.T) {
	hc, u := web(t, func(path, _ string) string {
		switch path {
		case "/release/bare":
			return `{"release-group":{"id":"g1"}}`
		case "/release-group/g1/front-500":
			return "ok"
		}
		return ""
	})
	c := &caa{ep: Endpoints{MusicBrainz: u, CAA: u}, hc: hc, mbs: true}
	if got, err := c.Find(t.Context(), "album", store.Missing{Name: "X", Artist: "Y", MBID: "bare"}); err != nil || !strings.HasSuffix(got, "/release-group/g1/front-500") {
		t.Fatalf("%q %v", got, err)
	}
	c.mbs = false
	if got, err := c.Find(t.Context(), "album", store.Missing{Name: "X", Artist: "Y", MBID: "bare"}); err != nil || got != "" {
		t.Fatalf("MusicBrainz is off: %q %v", got, err)
	}
}

func TestMusicBrainzHitMustMatch(t *testing.T) {
	hc, u := web(t, func(path, _ string) string {
		if path == "/release-group" { // the best hit always scores 100, also when it is something else
			return `{"release-groups":[{"id":"no","score":100,"title":"Time Machine","artist-credit":[{"name":"Band"}]},{"id":"yes","score":98,"title":"Time","artist-credit":[{"name":"Band"}]}]}`
		}
		return "ok"
	})
	c := &caa{ep: Endpoints{MusicBrainz: u, CAA: u}, hc: hc, mbs: true}
	if got, err := c.Find(t.Context(), "album", store.Missing{Name: "Time", Artist: "Band"}); err != nil || !strings.Contains(got, "/yes/") {
		t.Fatalf("%q %v", got, err)
	}
}

func TestCompilationFoundBySong(t *testing.T) {
	other := ""
	hc, u := web(t, func(path, q string) string {
		if path == "/recording" {
			if strings.Contains(q, "Secret Song") {
				t.Error("the song title must not be sent")
			}
			return `{"recordings":[{"artist-credit":[{"name":"Singer"}],"releases":[{"title":"Big Mix","release-group":{"id":"g1"}},{"title":"Else","release-group":{"id":"g9"}}` + other + `]}]}`
		}
		if path == "/search" {
			return `{"results":[{"trackName":"A","collectionName":"Big Mix","artistName":"Singer","collectionArtistName":"DJ One","artworkUrl100":"https://a/100x100bb.jpg"}` + strings.ReplaceAll(other, `{"title":"Big Mix","release-group":{"id":"g2"}}`,
				`{"trackName":"B","collectionName":"Big Mix","artistName":"Singer","collectionArtistName":"DJ Two","artworkUrl100":"https://b/100x100bb.jpg"}`) + `]}`
		}
		return "ok"
	})
	c, i, m := &caa{ep: Endpoints{MusicBrainz: u, CAA: u}, hc: hc, mbs: true}, &itunes{base: u, hc: hc}, store.Missing{Name: "Big Mix", Artist: "Singer"}
	if got, err := c.FindBySong(t.Context(), m); err != nil || !strings.Contains(got, "/g1/") {
		t.Fatalf("MusicBrainz: %q %v", got, err)
	}
	if got, err := i.FindBySong(t.Context(), m); err != nil || got != "https://a/1000x1000bb.jpg" {
		t.Fatalf("iTunes: %q %v", got, err)
	}
	other = `,{"title":"Big Mix","release-group":{"id":"g2"}}`
	for _, s := range []songSource{c, i} {
		if got, err := s.FindBySong(t.Context(), m); err != nil || got != "" {
			t.Fatalf("two albums with this title: want none, got %q %v", got, err)
		}
	}
}

func TestLooseSongGetsItsAlbum(t *testing.T) {
	hc, u := web(t, func(path, _ string) string {
		switch path {
		case "/search/track":
			return `{"data":[{"title":"Tune","artist":{"name":"Cover Band"},"album":{"id":1}},{"title":"Tune (feat. X)","artist":{"name":"Band"},"album":{"id":2}},{"title":"Tune","artist":{"name":"Band"},"album":{"id":3}}]}`
		case "/album/3":
			return `{"cover_xl":"https://hits","artist":{"name":"Various Artists"}}`
		case "/album/2":
			return `{"cover_xl":"https://own","artist":{"name":"Band"}}`
		case "/search":
			return `{"results":[{"trackName":"Tune","artistName":"Band","collectionArtistName":"Various Artists","artworkUrl100":"https://hits"},{"trackName":"Tune","artistName":"Band","artworkUrl100":"https://own"}]}`
		}
		return ""
	})
	st, _ := limitEnv(t, 0)
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Tune", TS: 1})
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Title", Album: "Title", TS: 2})
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Second", Album: "Title", TS: 3})
	all, _ := st.MissingImages("album", 9)
	if len(all) != 2 || all[0].Loose || !all[1].Loose {
		t.Fatalf("only the song without an album is loose: %+v", all)
	}
	if got, err := (&itunes{base: u, hc: hc}).FindBySong(t.Context(), all[1]); err != nil || got != "https://own" {
		t.Fatalf("iTunes: %q %v", got, err)
	}
	got, err := (&deezer{base: u, hc: hc}).FindBySong(t.Context(), all[1])
	if err != nil || got != "" { // the exact title is only on a hits collection
		t.Fatalf("Deezer: %q %v", got, err)
	}
}

func TestBusyMusicBrainzGetsARest(t *testing.T) {
	noGaps(t)
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked[r.URL.Path]++; asked["/release-group"]+asked["/recording"] == asks {
			w.Header().Set("Retry-After", "1") // what MusicBrainz says all day long
		}
		w.WriteHeader(503)
	}))
	defer srv.Close()
	mb := &caa{ep: Endpoints{MusicBrainz: srv.URL, CAA: srv.URL}, hc: srv.Client(), mbs: true}
	st, f := limitEnv(t, 7, mb)
	f.round(t.Context(), 50)
	if time.Until(mb.lane.until) < 50*time.Second {
		t.Fatal("MusicBrainz gets no rest")
	}
	wait(t, st, 55*time.Minute)
	if m, _ := st.MissingImages("album", 50); len(m) != 0 {
		t.Fatalf("%d albums come back within the hour, and bother all other sources again", len(m))
	}
	wait(t, st, 6*time.Minute)
	if m, _ := st.MissingImages("album", 50); len(m) != 7 {
		t.Fatalf("%d of 7 albums get their turn after an hour", len(m))
	}
	if n := asked["/release-group"] + asked["/recording"]; n != asks {
		t.Fatalf("MusicBrainz was asked %d times", n)
	}
}

func TestShortBusyAnswerIsSatOut(t *testing.T) {
	noGaps(t)
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n++; n < 5 { // on a bad day MusicBrainz answers one question in five
			w.WriteHeader(503)
			return
		}
		fmt.Fprint(w, `{}`)
	}))
	defer srv.Close()
	var l lane
	if err := l.get(t.Context(), srv.Client(), 0, srv.URL, &struct{}{}); err != nil || n != 5 {
		t.Fatalf("asked %d times: %v", n, err)
	}
}

// A source that keeps failing gets a pause, so the ones that work go on without waiting for it.
func TestFailingSourceDoesNotHoldUpOthers(t *testing.T) {
	noGaps(t)
	broken := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/search/") { // Deezer
			broken++
			w.WriteHeader(500)
			return
		}
		fmt.Fprintf(w, `{"results":[{"collectionName":%q,"artistName":"Band","artworkUrl100":"https://covers.example/a.jpg"}]}`, strings.TrimPrefix(r.URL.Query().Get("term"), "Band "))
	}))
	defer srv.Close()
	st, f := limitEnv(t, 8, &deezer{base: srv.URL, hc: srv.Client()}, &itunes{base: srv.URL, hc: srv.Client()})
	f.ImageTransport = imageFixture(testJPEG(t))
	f.round(t.Context(), 50)
	if a, _ := st.CountMissingImages(); a != 0 || broken != maxFails {
		t.Fatalf("%d albums without a cover, the broken source was asked %d times", a, broken)
	}
}

func TestDeezerQuotaIsAPause(t *testing.T) {
	hc, u := web(t, func(string, string) string {
		return `{"error":{"type":"Exception","message":"Quota limit exceeded","code":4}}`
	})
	var l *later
	if _, err := (&deezer{base: u, hc: hc}).Find(t.Context(), "artist", store.Missing{Name: "X"}); !errors.As(err, &l) {
		t.Fatalf("got %v", err)
	}
	if dzPic("https://cdn/images/cover//1000x1000.jpg") != "" || dzPic("https://cdn/images/cover/ab/1000x1000.jpg") == "" {
		t.Fatal("Deezer's empty picture must not be used")
	}
}

type ownLibrary struct {
	on    bool
	asked int
	err   error
	pic   []byte
	id    string
}

func (l *ownLibrary) ID() string      { return cmp.Or(l.id, "navidrome") }
func (l *ownLibrary) Connected() bool { return l.on }
func (l *ownLibrary) Cover(_ context.Context, m store.Missing) ([]byte, string, error) {
	l.asked++
	if m.Name == "Album 0" {
		return l.pic, "al-0", l.err
	}
	return nil, "", l.err
}

// 0.5.4 stored v4: a new number makes the server look for all earlier misses once more.
func TestEarlierMissesGetAnotherTry(t *testing.T) {
	if sig := (&Fetcher{Sources: []Source{&itunes{}}}).Signature(); sig == "v4:itunes" {
		t.Fatal("the rules changed, but the version did not")
	}
}

func TestOwnLibraryGoesFirst(t *testing.T) {
	st, f := limitEnv(t, 5)
	lib := &ownLibrary{pic: testJPEG(t)}
	f.Libraries = []Library{lib}
	f.round(t.Context(), 50)
	if m, _ := st.MissingImages("album", 50); len(m) != 5 || lib.asked != 0 {
		t.Fatal("without anyone to ask, nothing may be written off")
	}
	lib.on = true
	lib.err = errors.New("offline")
	f.round(t.Context(), 50)
	if lib.asked != maxFails {
		t.Fatalf("a library that is offline was asked %d times", lib.asked)
	}
	lib.err, f.lane("navidrome").until = nil, time.Time{}
	wait(t, st, 2*time.Hour)
	f.round(t.Context(), 50)
	var id int64
	st.DB.QueryRow(`SELECT id FROM albums WHERE title='Album 0'`).Scan(&id)
	if a, _ := st.CountMissingImages(); a != 4 || st.Setting(store.NavidromeCoverKey(id), "") != "al-0" {
		t.Fatalf("%d albums without a cover", a)
	}
}

// Two libraries: the first one that has the cover wins, and one that is offline does not hold up the other.
func TestSecondLibrary(t *testing.T) {
	st, f := limitEnv(t, 5)
	first, second := &ownLibrary{on: true, err: errors.New("offline")}, &ownLibrary{id: "jellyfin", on: true, pic: testJPEG(t)}
	f.Libraries = []Library{first, second}
	f.round(t.Context(), 50)
	var id int64
	st.DB.QueryRow(`SELECT id FROM albums WHERE title='Album 0'`).Scan(&id)
	if first.asked != maxFails || second.asked != 5 {
		t.Fatalf("asked %d and %d times", first.asked, second.asked)
	}
	if st.Setting(store.LibraryCoverKey("jellyfin", id), "") != "al-0" || st.Setting(store.NavidromeCoverKey(id), "") != "" || !f.fromLibrary(id) {
		t.Fatal("the cover came from the second one")
	}
}
