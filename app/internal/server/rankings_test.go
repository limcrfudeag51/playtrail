package server

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestRankedLibraryAndMonth(t *testing.T) {
	e := newEnv(t)
	e.login()
	now := time.Now().In(e.srv.loc())
	start := e.srv.startOfDay(now)
	add := func(name string, ts time.Time) {
		t.Helper()
		ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: ts.Unix(), Client: "Player"})
		if !ok || err != nil {
			t.Fatalf("listen: %v", err)
		}
	}
	add("Alpha", start.AddDate(0, 0, -8))
	add("Beta", start.AddDate(0, 0, -9))
	add("Beta", start.AddDate(0, 0, -10))
	add("Alpha", start)
	add("Alpha", start.AddDate(0, 0, -1))
	add("Gamma", start.AddDate(0, 0, -2))
	get := func(path string, out any) {
		t.Helper()
		r := e.do("GET", "/api/v1/"+path, nil, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), out) != nil {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body.String())
		}
	}
	for _, kind := range []string{"artist", "album", "track"} {
		var list []store.Item
		get(kind+"s?period=week&sort=plays&q=gamma", &list)
		if len(list) != 1 || list[0].Rank != 2 || list[0].Count != 1 {
			t.Fatalf("%s: %+v", kind, list)
		}
		get(kind+"s?period=all&sort=plays&limit=1&offset=1", &list)
		if len(list) != 1 || list[0].Title != "Beta" || list[0].Rank != 2 {
			t.Fatalf("pagination: %+v", list)
		}
		list = nil
		get("top?compare=1&period=week&kind="+kind, &list)
		if len(list) != 2 || list[0].Shift == nil || *list[0].Shift != 1 || !list[1].NewEntry {
			t.Fatalf("shift: %+v", list)
		}
	}
	var c map[string]int
	get("counts?period=week", &c)
	if c["listens"] != 3 || c["tracks"] != 2 || c["artists"] != 2 || c["albums"] != 2 {
		t.Fatal(c)
	}
	var home struct{ TopArtists []store.Item }
	get("home?period=week", &home)
	if len(home.TopArtists) != 2 || home.TopArtists[0].Shift == nil || *home.TopArtists[0].Shift != 1 {
		t.Fatal(home)
	}
	first := time.Date(2020, 2, 1, 0, 0, 0, 0, e.srv.loc())
	add("Edge", first.Add(-time.Second))
	add("Middle", first)
	add("Middle", first.AddDate(0, 1, 0).Add(-time.Second))
	add("Edge", first.AddDate(0, 1, 0))
	var m struct {
		Days                    []int
		Artists, Albums, Tracks []store.Item
	}
	get("year/month?y=2020&m=2", &m)
	if len(m.Days) != 29 || m.Days[0] != 1 || m.Days[28] != 1 || len(m.Artists) != 1 || m.Artists[0].Title != "Middle" || len(m.Albums) != 1 || len(m.Tracks) != 1 {
		t.Fatal(m)
	}
}

func TestYearComparesSamePeriodLastYear(t *testing.T) {
	e := newEnv(t)
	e.login()
	loc := e.srv.loc()
	now := time.Now().In(loc)
	if now.YearDay() == 1 || (now.Month() == 12 && now.Day() == 31) {
		t.Skip("needs a day between 2 January and 30 December")
	}
	y := now.Year()
	for _, ts := range []time.Time{
		time.Date(y-1, 1, 1, 12, 0, 0, 0, loc),   // last year, before today's date: counts
		time.Date(y-1, 12, 31, 12, 0, 0, 0, loc), // last year, after today's date: not yet
		now.Add(-time.Minute),
	} {
		e.st.AddListen(store.Listen{Artists: []string{"Band"}, Track: ts.String(), Album: "Record", TS: ts.Unix()})
	}
	var cur struct{ PrevSoFar *int }
	json.Unmarshal(e.do("GET", "/api/v1/year", nil, nil).Body.Bytes(), &cur)
	if cur.PrevSoFar == nil || *cur.PrevSoFar != 1 {
		t.Fatalf("this year: want prevSoFar 1, got %v", cur.PrevSoFar)
	}
	var past struct{ PrevSoFar *int }
	json.Unmarshal(e.do("GET", "/api/v1/year?y="+time.Date(y-1, 1, 1, 0, 0, 0, 0, loc).Format("2006"), nil, nil).Body.Bytes(), &past)
	if past.PrevSoFar != nil {
		t.Fatalf("a finished year compares with all of the year before, got %v", *past.PrevSoFar)
	}
}

func TestYearGivesArtistPerMonthAndListensPerDay(t *testing.T) {
	e := newEnv(t)
	e.login()
	loc := e.srv.loc()
	add := func(artist string, ts time.Time) {
		e.st.AddListen(store.Listen{Artists: []string{artist}, Track: artist, Album: "Record", TS: ts.Unix()})
	}
	feb := time.Date(2020, 2, 1, 0, 0, 0, 0, loc)
	add("January", feb.Add(-time.Second)) // the last second of January is not February's
	add("February", feb)
	add("February", feb.Add(time.Hour))
	add("Other", feb.Add(2*time.Hour))
	add("December", time.Date(2020, 12, 31, 23, 59, 59, 0, loc))
	type year struct {
		Days         []int
		MonthArtists []*store.Item
	}
	var d year
	json.Unmarshal(e.do("GET", "/api/v1/year?y=2020", nil, nil).Body.Bytes(), &d)
	if len(d.Days) != 366 || d.Days[30] != 1 || d.Days[31] != 3 || d.Days[365] != 1 { // a leap year
		t.Fatal(len(d.Days), d.Days)
	}
	if len(d.MonthArtists) != 12 || d.MonthArtists[2] != nil {
		t.Fatal(d.MonthArtists)
	}
	for m, want := range map[int]string{0: "January", 1: "February", 11: "December"} {
		if a := d.MonthArtists[m]; a == nil || a.Title != want {
			t.Fatalf("month %d: want %s, got %v", m+1, want, a)
		}
	}
	now := time.Now().In(loc)
	add("Now", now.Add(-time.Second))
	var cur year
	json.Unmarshal(e.do("GET", "/api/v1/year", nil, nil).Body.Bytes(), &cur)
	if n := len(cur.Days); n < now.YearDay() || n > now.YearDay()+1 {
		t.Fatalf("this year stops at today: want %d days, got %d", now.YearDay(), n)
	}
}

func TestClimbersBetweenTwoPeriods(t *testing.T) {
	e := newEnv(t)
	e.login()
	loc := e.srv.loc()
	add := func(name string, ts ...time.Time) {
		t.Helper()
		for _, x := range ts {
			if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: x.Unix(), Client: "Player"}); !ok || err != nil {
				t.Fatalf("listen: %v", err)
			}
		}
	}
	at := func(y, m, d, h int) time.Time { return time.Date(y, time.Month(m), d, h, 0, 0, 0, loc) }
	// January against February 2021, and one listen just outside each of them
	add("Riser", at(2021, 1, 31, 23), at(2021, 2, 1, 0), at(2021, 2, 10, 12), at(2021, 2, 28, 23))
	add("Faller", at(2021, 1, 4, 1), at(2021, 1, 5, 1), at(2021, 2, 5, 1))
	add("New", at(2021, 2, 6, 1), at(2021, 3, 1, 0))
	get := func(q string) []store.Item {
		t.Helper()
		var list []store.Item
		r := e.do("GET", "/api/v1/climbers?"+q, nil, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &list) != nil {
			t.Fatalf("%s: %d %s", q, r.Code, r.Body.String())
		}
		return list
	}
	for _, kind := range []string{"artist", "album", "track"} {
		l := get("unit=month&from=2021-02-01&than=2021-01-01&kind=" + kind)
		if len(l) != 2 || l[0].Title != "Riser" || l[0].Up != 2 || l[0].Count != 3 || l[1].Title != "New" || l[1].Up != 1 || l[1].Rank != 0 {
			t.Fatalf("%s: %+v", kind, l)
		}
	}
	if l := get("unit=month&from=2021-01-01&than=2021-02-01&kind=artist"); len(l) != 1 || l[0].Title != "Faller" {
		t.Fatalf("the other way around: %+v", l)
	}
	if l := get("unit=week&from=2021-02-01&than=2021-01-04&kind=artist"); len(l) != 2 { // Riser 0 -> 1, New 0 -> 1, Faller 2 -> 1
		t.Fatalf("week: %+v", l)
	}
	if l := get("unit=day&from=2021-02-10&than=2021-02-05&kind=artist"); len(l) != 1 || l[0].Title != "Riser" {
		t.Fatalf("day: %+v", l)
	}
	// today is still running, so yesterday only counts up to now
	now := time.Now().In(loc)
	if now.Hour() < 23 && now.Hour() > 0 {
		add("Evening", now.Add(-time.Minute), now.AddDate(0, 0, -1).Add(30*time.Minute))
		day := func(n int) string { return now.AddDate(0, 0, n).Format("2006-01-02") }
		if l := get("unit=day&kind=artist&from=" + day(0) + "&than=" + day(-1)); len(l) != 1 || l[0].Up != 1 {
			t.Fatalf("running day: %+v", l)
		}
	}
	for _, q := range []string{"unit=year&from=2021-01-01&than=2020-01-01&kind=artist", "unit=day&from=x&than=2021-01-01&kind=artist", "unit=day&from=2999-01-01&than=2021-01-01&kind=artist", "unit=day&from=2021-01-01&than=2021-01-02&kind=x"} {
		if r := e.do("GET", "/api/v1/climbers?"+q, nil, nil); r.Code != 400 {
			t.Fatalf("%s: %d", q, r.Code)
		}
	}
}

// Most played of a period someone picked: only what was played in it, against all of the one before.
func TestTopOfAChosenPeriod(t *testing.T) {
	e := newEnv(t)
	e.login()
	loc := e.srv.loc()
	add := func(name string, ts ...time.Time) {
		t.Helper()
		for _, x := range ts {
			if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: x.Unix(), Client: "Player"}); !ok || err != nil {
				t.Fatalf("listen: %v", err)
			}
		}
	}
	at := func(y, m, d, h int) time.Time { return time.Date(y, time.Month(m), d, h, 0, 0, 0, loc) }
	add("Old", at(2020, 12, 31, 23), at(2021, 1, 4, 1), at(2021, 1, 5, 1), at(2021, 2, 5, 1))
	add("Riser", at(2021, 1, 31, 23), at(2021, 2, 1, 0), at(2021, 2, 10, 12), at(2021, 2, 28, 23))
	add("Next", at(2021, 3, 1, 0), at(2022, 1, 1, 0))
	get := func(q string) string {
		t.Helper()
		var list []store.Item
		r := e.do("GET", "/api/v1/top?"+q, nil, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &list) != nil {
			t.Fatalf("%s: %d %s", q, r.Code, r.Body.String())
		}
		out := []string{}
		for _, x := range list {
			s := x.Title + strconv.Itoa(x.Count)
			if x.NewEntry {
				s += "new"
			} else if x.Shift != nil {
				s += strconv.Itoa(*x.Shift)
			}
			out = append(out, s)
		}
		return strings.Join(out, " ")
	}
	for q, want := range map[string]string{
		"period=month&from=2021-02-01":             "Riser31 Old1-1",
		"period=month&from=2021-02-17":             "Riser31 Old1-1", // any day in it
		"period=year&from=2021-01-01":              "Riser4new Old3-1 Next1new",
		"period=day&from=2021-02-10":               "Riser1new",
		"period=week&from=2021-02-03&calendar=mon": "Old1new Riser1-1",  // from Monday 1 February
		"period=week&from=2021-02-03&calendar=sun": "Riser2new Old1new", // from Sunday 31 January
		"period=week&from=2021-02-15":              "",
	} {
		for _, kind := range []string{"artist", "album", "track"} {
			if got := get(q + "&kind=" + kind); got != want {
				t.Errorf("%s %s: got %q, want %q", q, kind, got, want)
			}
		}
	}
	for _, q := range []string{"period=month&from=x", "period=month&from=2999-01-01", "period=all&from=2021-01-01", "period=quarter&from=2021-01-01"} {
		if r := e.do("GET", "/api/v1/top?kind=artist&"+q, nil, nil); r.Code != 400 {
			t.Errorf("%s: %d", q, r.Code)
		}
	}
	// a month that is still running is compared with the one before it up to the same moment
	now := at(2026, 12, 29, 15)
	if from, to, prev, prevTo := chosenPeriod(at(2026, 12, 3, 0), now, "month", ""); from != at(2026, 12, 1, 0) || to != at(2027, 1, 1, 0) || prev != at(2026, 11, 1, 0) || prevTo != at(2026, 11, 29, 15) {
		t.Errorf("running month: %v %v %v %v", from, to, prev, prevTo)
	}
}

// "Everything" in Charts loads a part at a time: the parts follow each other, and a place is counted from the top of the whole chart.
func TestChartsComeInParts(t *testing.T) {
	e := newEnv(t)
	e.login()
	loc := e.srv.loc()
	for i := range 6 { // Artist 0 is played most in February, Artist 5 in January
		name := "Artist " + strconv.Itoa(i)
		for n := range 12 {
			month := time.February
			if n >= 12-i {
				month = time.January
			}
			ts := time.Date(2021, month, 1+i, n, 0, 0, 0, loc).Unix()
			if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: ts, Client: "Player"}); !ok || err != nil {
				t.Fatalf("listen: %v", err)
			}
		}
	}
	get := func(q string) []store.Item {
		t.Helper()
		var list []store.Item
		r := e.do("GET", "/api/v1/"+q, nil, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &list) != nil || list == nil {
			t.Fatalf("%s: %d %s", q, r.Code, r.Body.String())
		}
		return list
	}
	for _, q := range []string{"top?kind=artist&period=month&from=2021-02-01", "top?kind=album&period=all", "top?compare=1&kind=track&period=all", "climbers?kind=artist&unit=month&from=2021-02-01&than=2021-01-01"} {
		whole, parts := get(q+"&limit=100"), []store.Item{}
		if len(whole) < 5 {
			t.Fatalf("%s: %d items", q, len(whole))
		}
		for off := 0; off < len(whole); off += 2 {
			parts = append(parts, get(q+"&limit=2&offset="+strconv.Itoa(off))...)
		}
		if !reflect.DeepEqual(whole, parts) {
			t.Fatalf("%s: the parts differ from the whole\n%+v\n%+v", q, whole, parts)
		}
		if l := get(q + "&limit=2&offset=100"); len(l) != 0 {
			t.Fatalf("%s: past the end: %+v", q, l)
		}
	}
}

// Scrolling down a long chart works out blocks of 500 once, and every part is still the same as in the whole chart.
func TestLongChartIsWorkedOutInBlocks(t *testing.T) {
	e, times := newEnv(t), 0
	rank := func(n int) ([]store.Item, error) {
		times++
		items := []store.Item{}
		for i := range min(n, 1130) {
			items = append(items, store.Item{ID: int64(i + 1), Title: strconv.Itoa(i), Shift: &i})
		}
		return items, nil
	}
	part := func(off, lim int) []store.Item {
		t.Helper()
		items, err := e.srv.chartPart("test", off, lim, rank)
		if err != nil || len(items) != max(0, min(lim, 1130-off)) || (len(items) > 0 && (items[0].ID != int64(off+1) || *items[0].Shift != off)) {
			t.Fatalf("%d+%d: %d items: %v", off, lim, len(items), err)
		}
		return items
	}
	for off := 0; off < 1200; off += 100 {
		part(off, 100)
	}
	if times != 4 { // the first hundred, and three blocks
		t.Errorf("worked out %d times, want 4", times)
	}
	part(450, 100) // over the edge of a block
	part(5000, 100)
	e.srv.Changed()
	if part(100, 100); times != 7 {
		t.Errorf("after a new listen: worked out %d times, want 7", times)
	}
}

// Home asks only whether a year has listens; a year without any, or an empty library, has none.
func TestYearHasListens(t *testing.T) {
	e := newEnv(t)
	e.login()
	has := func(y string) bool {
		var d struct{ Any bool }
		json.Unmarshal(e.do("GET", "/api/v1/year?any=1&y="+y, nil, nil).Body.Bytes(), &d)
		return d.Any
	}
	if has("2024") {
		t.Error("an empty library has no 2024")
	}
	for _, ts := range []time.Time{time.Date(2023, 12, 31, 23, 59, 59, 0, e.srv.loc()), time.Date(2025, 1, 1, 0, 0, 0, 0, e.srv.loc())} {
		e.st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Song", Album: "Record", TS: ts.Unix()})
	}
	e.srv.Changed()
	if has("2024") || !has("2023") || !has("2025") {
		t.Error("2023 and 2025 have a listen, 2024 has not")
	}
}
