package server

import (
	"encoding/json"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestSinceDayIsMidnightInTheConfiguredZone(t *testing.T) {
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip("no tzdata")
	}
	s := &Server{Cfg: Config{TZ: ams}}
	now := time.Now().In(ams)
	want := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ams).Unix()
	if got := s.since("day", ""); got != want {
		t.Fatalf("since(day) = %d, want midnight %d", got, want)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ams)
	if got := s.since("week", ""); got != today.AddDate(0, 0, -6).Unix() {
		t.Fatalf("week must cover the last 7 days including today, got %d", got)
	}
	if got := s.since("month", ""); got != today.AddDate(0, 0, -29).Unix() {
		t.Fatalf("month must cover the last 30 days including today, got %d", got)
	}
	if y := time.Unix(s.since("year", ""), 0).In(ams); y.YearDay() != 1 || y.Year() != now.Year() {
		t.Fatalf("year must start on 1 January, got %v", y)
	}
	if (&Server{}).since("all", "") != 0 {
		t.Fatal("all has no start")
	}
	(&Server{}).since("day", "") // nil zone must not panic
}

func TestCalendarPeriods(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip("no tzdata")
	}
	const layout = "2006-01-02 15:04"
	for _, c := range []struct{ now, period, cal, start, from, to string }{
		// a Sunday: the last day of a week from Monday, the first of one from Sunday
		{"2026-12-27 15:30", "week", "mon", "2026-12-21 00:00", "2026-12-14 00:00", "2026-12-20 15:30"},
		{"2026-12-27 15:30", "week", "sun", "2026-12-27 00:00", "2026-12-20 00:00", "2026-12-20 15:30"},
		{"2026-12-28 15:30", "week", "mon", "2026-12-28 00:00", "2026-12-21 00:00", "2026-12-21 15:30"},
		{"2027-01-01 09:00", "week", "mon", "2026-12-28 00:00", "2026-12-21 00:00", "2026-12-25 09:00"}, // over New Year
		{"2026-12-27 15:30", "month", "mon", "2026-12-01 00:00", "2026-11-01 00:00", "2026-11-27 15:30"},
		{"2027-01-01 09:00", "month", "sun", "2027-01-01 00:00", "2026-12-01 00:00", "2026-12-01 09:00"},
		{"2026-03-31 12:00", "month", "mon", "2026-03-01 00:00", "2026-02-01 00:00", "2026-03-01 00:00"}, // no 31 February; the clock changed on the 29th
		// without a calendar: the last 7 or 30 days against the ones before
		{"2026-12-27 15:30", "week", "", "2026-12-21 00:00", "2026-12-14 00:00", "2026-12-21 00:00"},
		{"2026-12-27 15:30", "month", "", "2026-11-28 00:00", "2026-10-29 00:00", "2026-11-28 00:00"},
		// day and year are the same either way
		{"2026-12-27 15:30", "quarter", "mon", "2026-09-29 00:00", "2026-07-01 00:00", "2026-09-29 00:00"},
		{"2026-12-27 15:30", "day", "mon", "2026-12-27 00:00", "2026-12-26 00:00", "2026-12-26 15:30"},
		{"2026-12-27 15:30", "year", "mon", "2026-01-01 00:00", "2025-01-01 00:00", "2025-12-27 15:30"},
	} {
		now, err := time.ParseInLocation(layout, c.now, loc)
		if err != nil {
			t.Fatal(err)
		}
		y, m, d := now.Date()
		start := periodStart(time.Date(y, m, d, 0, 0, 0, 0, loc), c.period, c.cal)
		from, to := periodBefore(start, now, c.period, c.cal)
		if got := [3]string{start.Format(layout), from.Format(layout), to.Format(layout)}; got != [3]string{c.start, c.from, c.to} {
			t.Errorf("%s %s %q: got %v, want %v", c.now, c.period, c.cal, got, [3]string{c.start, c.from, c.to})
		}
	}
}

// Every list that takes a period takes the calendar too, and never gets the answer for the other way of counting.
func TestCalendarInEveryList(t *testing.T) {
	e := newEnv(t)
	e.login()
	month := time.Unix(e.srv.since("month", "mon"), 0)
	add := func(name string, ts time.Time) {
		t.Helper()
		if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: ts.Unix(), Client: "Player"}); !ok || err != nil {
			t.Fatalf("listen: %v", err)
		}
	}
	add("Now", time.Now().Add(-time.Second))
	add("Before", month.Add(-2*time.Second)) // last month, but on most days within the last 30 days
	rolling := 1
	if month.Add(-2*time.Second).Unix() >= e.srv.since("month", "") {
		rolling = 2
	}
	if time.Now().Add(-2 * time.Second).Before(month) {
		t.Skip("the month has only just begun")
	}
	get := func(path string, out any) {
		t.Helper()
		r := e.do("GET", "/api/v1/"+path, nil, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), out) != nil {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
	}
	for _, c := range []struct {
		q string
		n int
	}{{"period=month", rolling}, {"period=month&calendar=mon", 1}, {"period=month&calendar=sun", 1}, {"period=month&calendar=x", rolling}} {
		var home struct {
			Total      int
			TopArtists []store.Item
		}
		get("home?"+c.q, &home)
		var counts map[string]int
		get("counts?"+c.q, &counts)
		if home.Total != c.n || len(home.TopArtists) != c.n || counts["listens"] != c.n {
			t.Fatalf("%s: want %d, home %+v, counts %v", c.q, c.n, home, counts)
		}
		for _, path := range []string{"artists?", "albums?", "tracks?", "top?kind=artist&", "top?compare=1&kind=artist&"} {
			var list []store.Item
			get(path+c.q, &list)
			if len(list) != c.n {
				t.Fatalf("%s%s: want %d, got %+v", path, c.q, c.n, list)
			}
		}
	}
}
