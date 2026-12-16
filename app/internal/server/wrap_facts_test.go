package server

import (
	"encoding/json"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestYearStoryCalendar(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	at := func(m time.Month, d, h, min int) int64 { return time.Date(2024, m, d, h, min, 0, 0, loc).Unix() }
	s := &Server{Cfg: Config{TZ: loc}}
	ps := []store.Play{
		{TS: at(3, 30, 23, 50), TrackID: 7, Title: "A", Ar: []store.Ref{{ID: 1, Title: "X"}}},
		{TS: at(3, 31, 0, 20), TrackID: 8, AlbumID: 3, Image: "cover", Title: "B", Ar: []store.Ref{{ID: 2, Title: "Y"}}},
		{TS: at(3, 31, 23, 15), TrackID: 7, Title: "A"},
		{TS: at(3, 31, 23, 46), TrackID: 7, Title: "A"},
		{TS: at(4, 3, 23, 5), TrackID: 7, Title: "A", Ar: []store.Ref{{ID: 1, Title: "X"}}},
	}
	w := s.buildWrap(ps, loc, 7)
	if len(w.Calendar) != 366 || w.Calendar[90] != 3 || w.Weekdays[0] != 3 || w.LongestStreak != 2 || w.StreakEnd != "2024-03-31" || w.Silence != 2 || w.SilenceStart != "2024-04-01" || w.SilenceEnd != "2024-04-02" {
		t.Fatalf("calendar %+v", w)
	}
	if len(w.DayParts) != 366 || w.DayParts[90] != 4 || w.DayParts[91] != 0 || w.BusiestHours[0] != 1 || w.BusiestHours[23] != 2 {
		t.Fatal("signal must use local calendar days and hours across DST")
	}
	if len(w.SessionCovers) != 1 || w.SessionCovers[0].Image != "cover" || w.SessionSeconds != 1800 || w.SessionCount != 2 || w.SessionArtists != 2 || w.SessionFirst != "A" || w.SessionLast != "B" {
		t.Fatalf("session %+v", w)
	}
	if w.LoyalID != 1 || w.Loyal != "X" || w.LoyalMonths != 2 || w.HabitDays != 3 || w.HabitHour != 23 || w.Once == nil || w.Once.TrackID != 8 || w.TopDayCount != 2 || w.TopDay != "2024-03-31" || w.QuietDay != "2024-03-30" {
		t.Fatalf("tracks %+v", w)
	}
	for _, sample := range [][]store.Play{nil, ps[:1]} {
		x := s.buildWrap(sample, loc, 7)
		if x.Silence != 0 || x.SessionCount != 0 || x.Habit != nil {
			t.Fatalf("sparse %+v", x)
		}
	}
}

func TestYearStoryAPI(t *testing.T) {
	e := newEnv(t)
	e.login()
	for i, year := range []int{1985, 2020, 0, 2030, 1970} {
		l := store.Listen{Artists: []string{"Band"}, Track: string(rune('A' + i)), Album: string(rune('A' + i)), TS: time.Date(2024+i/4, 6, i+1, 12, 0, 0, 0, time.UTC).Unix()}
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		_, album, _, _, _ := e.st.FindNowPlaying(l)
		if err := e.st.SetImage("album", album, l.Album); err != nil {
			t.Fatal(err)
		}
		if err := e.st.SetAlbumYear(album, year); err != nil {
			t.Fatal(err)
		}
	}
	artists, err := e.st.TopBetween("artist", 0, 2000000000, 1, 0)
	if err != nil || len(artists) != 1 {
		t.Fatal(artists, err)
	}
	if err := e.st.SetImage("artist", artists[0].ID, "portrait"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "A", Album: "A", TS: time.Date(2024, 7, 5, 12, 0, 0, 0, time.UTC).Unix()}); err != nil {
		t.Fatal(err)
	}
	rr := e.do("GET", "/api/v1/wrapped?y=2024", nil, nil)
	var w wrapStats
	if err := json.Unmarshal(rr.Body.Bytes(), &w); err != nil || w.ArtistCards[artists[0].ID] != (cardStats{"2024-06-01", 5}) || w.Oldest == nil || w.Oldest.Year != 1985 || w.Newest == nil || w.Newest.Title != "B" || w.Newest.Image != "B" || w.Oldest.Image != "A" || w.LoyalImage != "portrait" || w.LongestStreak != 4 || len(w.Calendar) != 366 || w.Once == nil {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
}

func TestRewindCovers(t *testing.T) {
	loc := time.FixedZone("local", 3600)
	start := time.Date(2026, 1, 1, 0, 15, 0, 0, loc)
	var plays []store.Play
	for i := range 15 {
		plays = append(plays, store.Play{TS: start.AddDate(0, 0, i).Unix(), AlbumID: int64(i + 1), Image: string(rune('A' + i))})
	}
	plays = append(plays, store.Play{TS: start.AddDate(0, 0, 16).Unix(), AlbumID: 1, Image: "A"}, store.Play{TS: start.AddDate(0, 0, 17).Unix(), AlbumID: 99})
	for _, n := range []int{0, 1, 4, len(plays)} {
		var w wrapStats
		w.facts(plays[:n], loc, 0)
		if len(w.RewindCovers) != min(n, 12) {
			t.Fatalf("got %v for %d listens", w.RewindCovers, n)
		}
		seen := map[int64]bool{}
		for i, c := range w.RewindCovers {
			if seen[c.AlbumID] || c.Image == "" || i > 0 && c.Day > w.RewindCovers[i-1].Day {
				t.Fatal(w.RewindCovers)
			}
			seen[c.AlbumID] = true
		}
		if n == len(plays) && (w.RewindCovers[0].Day != "2026-01-17" || w.RewindCovers[len(w.RewindCovers)-1].Day > "2026-01-02") {
			t.Fatal(w.RewindCovers)
		}
		if n == 1 && w.RewindCovers[0].Day != "2026-01-01" {
			t.Fatal(w.RewindCovers)
		}
	}
}

func TestRewindArtistCards(t *testing.T) {
	loc := time.FixedZone("local", 3600)
	both := []store.Ref{{ID: 7}, {ID: 8}}
	plays := []store.Play{
		{TS: time.Date(2026, 1, 31, 23, 30, 0, 0, time.UTC).Unix(), Ar: both},
		{TS: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC).Unix(), Ar: both},
		{TS: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC).Unix(), Ar: []store.Ref{{ID: 8}, {ID: 9}}},
	}
	var w wrapStats
	w.artistCards(plays, []store.Item{{ID: 7}, {ID: 8}}, loc)
	if len(w.ArtistCards) != 2 || w.ArtistCards[7] != (cardStats{"2026-02-01", 1}) || w.ArtistCards[8] != (cardStats{"2026-02-01", 2}) {
		t.Fatal(w.ArtistCards)
	}
}
