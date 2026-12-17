package server

import (
	"encoding/json"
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
