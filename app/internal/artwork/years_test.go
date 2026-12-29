package artwork

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

// noGaps takes away the waiting between requests.
func noGaps(t *testing.T) {
	was := []time.Duration{mbGap, itunesGap, spotifyGap, deezerGap, again, itemGap}
	mbGap, itunesGap, spotifyGap, deezerGap, again, itemGap = 0, 0, 0, 0, 0, 0
	t.Cleanup(func() {
		mbGap, itunesGap, spotifyGap, deezerGap, again, itemGap = was[0], was[1], was[2], was[3], was[4], was[5]
	})
}

func TestYearRoundFindsReleaseYears(t *testing.T) {
	noGaps(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/release/mb-1": // known release: the year of its first edition, not of this reissue
			fmt.Fprint(w, `{"date":"2019-09-27","release-group":{"first-release-date":"1969-09-26"}}`)
		case r.URL.Path == "/release-group" && strings.Contains(q.Get("query"), `"Rumours"`) && !strings.Contains(q.Get("query"), "Remaster"):
			fmt.Fprint(w, `{"release-groups":[{"id":"rg","score":100,"first-release-date":"1977-02-04"}]}`)
		case r.URL.Path == "/release-group" && strings.Contains(q.Get("query"), "Kapot"):
			http.Error(w, "outage", 500)
		case r.URL.Path == "/release-group":
			fmt.Fprint(w, `{"release-groups":[]}`)
		case r.URL.Path == "/search" && strings.Contains(q.Get("term"), "New"):
			fmt.Fprint(w, `{"results":[{"collectionName":"New - Single","artistName":"Test Band","releaseDate":"2021-05-07T07:00:00Z"}]}`)
		case r.URL.Path == "/search":
			fmt.Fprint(w, `{"results":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	album := map[string]int64{}
	for i, l := range []store.Listen{
		{Artists: []string{"Fleetwood Mac"}, Track: "Dreams", Album: "Rumours (Remastered)"},
		{Artists: []string{"The Beatles"}, Track: "Something", Album: "Abbey Road", AlbumMBID: "mb-1"},
		{Artists: []string{"Test Band"}, Track: "New", Album: "New - Single"},
		{Artists: []string{"Nobody"}, Track: "Stil", Album: "Unknown"},
		{Artists: []string{"Outage"}, Track: "Ruis", Album: "Kapot"},
	} {
		l.TS = int64(100 + i)
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		_, id, _, _, _ := st.FindNowPlaying(l)
		album[l.Album] = id
	}
	hc := srv.Client()
	f := &Fetcher{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: Sources(map[string]bool{"caa": true, "musicbrainz": true, "itunes": true}, Endpoints{MusicBrainz: srv.URL, CAA: srv.URL, ITunes: srv.URL}, hc)}

	if _, n := f.yearRound(t.Context(), 10); n != 3 {
		t.Fatalf("want 3 years found, got %d", n)
	}
	h, _ := st.ReleaseYears(0, 1000)
	if h[1977] != 1 || h[1969] != 1 || h[2021] != 1 || len(h) != 3 {
		t.Fatalf("years per listen: %v", h)
	}
	m, _ := st.MissingYears(10) // "Unknown" is settled as unknown; "Kapot" failed on an error, so it is tried again
	if len(m) != 1 || m[0].ID != album["Kapot"] {
		t.Fatalf("still missing: %+v", m)
	}
}

func TestYearOf(t *testing.T) {
	for in, want := range map[string]int{"1977-02-04": 1977, "2021-05-07T07:00:00Z": 2021, "1969": 1969, "": 0, "19": 0, "0000-01-01": 0, "abcd": 0, "9999": 0} {
		if got := yearOf(in); got != want {
			t.Errorf("yearOf(%q) = %d, want %d", in, got, want)
		}
	}
}

// MusicBrainz is often too busy. The round then goes on with what Apple knows, without asking Apple the same thing every minute.
func TestYearRoundGoesOnWhileMusicBrainzPauses(t *testing.T) {
	noGaps(t)
	mb, busy, it := 0, true, map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search" {
			term := r.URL.Query().Get("term")
			it[term]++
			if term == "Band Four" {
				fmt.Fprint(w, `{"results":[{"collectionName":"Four","artistName":"Band","releaseDate":"2004-05-07T07:00:00Z"}]}`)
				return
			}
			fmt.Fprint(w, `{"results":[]}`)
			return
		}
		mb++
		if busy {
			http.Error(w, "too busy", 503)
			return
		}
		fmt.Fprint(w, `{"release-groups":[]}`)
	}))
	defer srv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i, a := range []string{"One", "Two", "Three", "Four"} {
		for n := range 4 - i { // the most played goes first
			st.AddListen(store.Listen{Artists: []string{"Band"}, Track: a, Album: a, TS: int64(1000*i + 100*n + 100)})
		}
	}
	f := &Fetcher{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: Sources(map[string]bool{"caa": true, "musicbrainz": true, "itunes": true}, Endpoints{MusicBrainz: srv.URL, CAA: srv.URL, ITunes: srv.URL}, srv.Client())}
	left := func() int { m, _ := st.MissingYears(10); return len(m) }

	found := 0
	for full := true; full; { // batches of two: the albums that wait must not keep the last one from its turn
		var n int
		full, n = f.yearRound(t.Context(), 2)
		found += n
	}
	if found != 1 || left() != 3 {
		t.Fatalf("found %d, still open %d: want the year of the last album, and the others not settled as unknown", found, left())
	}
	f.yearRound(t.Context(), 10)
	if mb != asks {
		t.Fatalf("MusicBrainz asked %d× during its pause, want %d", mb, asks)
	}
	busy = false
	for _, s := range f.Sources {
		if c, ok := s.(*caa); ok {
			c.lane.until = time.Time{}
		}
	}
	f.yearRound(t.Context(), 10)
	if mb != asks+3 || left() != 0 || len(f.yearMisses) != 0 {
		t.Fatalf("after the pause: MusicBrainz asked %d×, still open %d, remembered %d", mb, left(), len(f.yearMisses))
	}
	for term, n := range it {
		if n != 1 {
			t.Errorf("Apple was asked %d× for %q", n, term)
		}
	}
}

// An album a source fails on must not be the first one again in every round.
func TestYearRoundLeavesFailingAlbumsForLater(t *testing.T) {
	noGaps(t)
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		term := r.URL.Query().Get("term")
		asked[term]++
		if term == "Band Bad" {
			http.Error(w, "outage", 500)
			return
		}
		fmt.Fprintf(w, `{"results":[{"collectionName":%q,"artistName":"Band","releaseDate":"2004-05-07T07:00:00Z"}]}`, strings.TrimPrefix(term, "Band "))
	}))
	defer srv.Close()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for ts, a := range []string{"Bad", "Bad", "Good"} {
		st.AddListen(store.Listen{Artists: []string{"Band"}, Track: a, Album: a, TS: int64(1000 * (ts + 1))})
	}
	f := &Fetcher{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Sources: Sources(map[string]bool{"itunes": true}, Endpoints{ITunes: srv.URL}, srv.Client())}
	f.yearRound(t.Context(), 1)
	if _, n := f.yearRound(t.Context(), 1); n != 1 || asked["Band Bad"] != 1 {
		t.Fatalf("found %d, asked %v", n, asked)
	}
}
