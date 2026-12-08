package server

import (
	"encoding/json"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestBuildWrap(t *testing.T) {
	s := &Server{Cfg: Config{TZ: time.UTC}}
	at := func(m time.Month, d, h int) int64 { return time.Date(2026, m, d, h, 0, 0, 0, time.UTC).Unix() }
	plays := []store.Play{
		{TS: at(3, 1, 8), TrackID: 1, Client: "Navidrome"},
		{TS: at(3, 2, 8), TrackID: 1, Client: "navidrome"},
		{TS: at(3, 3, 21), TrackID: 1, Client: "navidrome"},
		{TS: at(5, 10, 21), TrackID: 2, Client: "Spotify"},
		{TS: at(5, 10, 22), TrackID: 2, Client: ""},
		{TS: at(5, 10, 23), TrackID: 2, Client: "Spotify"},
		{TS: at(5, 10, 23), TrackID: 3, Client: "multi-scrobbler"},
	}
	w := s.buildWrap(plays, time.UTC, 1)
	if w.Hours[8] != 2 || w.Hours[23] != 2 {
		t.Errorf("hours: %v", w.Hours)
	}
	if len(w.Apps) != 2 || w.Apps[0].Name != "Navidrome" || w.Apps[0].Count != 3 || w.Apps[1].Count != 2 {
		t.Errorf("apps: %+v", w.Apps) // casing merged, most used spelling, no empty app
	}
	if w.BusiestDay != "2026-05-10" || w.BusiestCount != 4 {
		t.Errorf("busiest: %s %d", w.BusiestDay, w.BusiestCount)
	}
	if w.Repeat == nil || w.Repeat.TrackID != 2 || w.RepeatCount != 3 || w.RepeatDay != "2026-05-10" {
		t.Errorf("repeat: %+v %d %s", w.Repeat, w.RepeatCount, w.RepeatDay)
	}
	if w.LongestStreak != 3 || w.TopTrackMonth != 2 {
		t.Errorf("streak %d month %d", w.LongestStreak, w.TopTrackMonth)
	}
	if e := s.buildWrap(plays[:1], time.UTC, 0); e.Repeat != nil || e.RepeatCount != 0 || e.TopTrackMonth != -1 {
		t.Errorf("single play: %+v", e)
	}
}

func TestListenAge(t *testing.T) {
	// middle year 2009 (10 + 30 of 65 known listens), so someone who was 18 then is 35 in 2026
	if age, mid, share := listenAge(map[int]int{1985: 10, 2009: 30, 2024: 25}, 70, 2026); age != 33 || mid != 2011 || share != 92 { // average year, so old favourites count too
		t.Errorf("age %d mid %d share %d", age, mid, share)
	}
	if age, _, _ := listenAge(map[int]int{2026: 40}, 40, 2026); age != 18 {
		t.Errorf("only this year's music: age %d, want 18", age)
	}
	if age, _, share := listenAge(map[int]int{2000: 30}, 100, 2026); age != 0 || share != 30 {
		t.Errorf("less than a third known must give no age (but its share), got %d, %d%%", age, share)
	}
	if age, _, _ := listenAge(map[int]int{2000: 40}, 100, 2026); age != 44 {
		t.Errorf("40%% known is enough, got age %d", age)
	}
	if age, _, _ := listenAge(map[int]int{2000: 10}, 10, 2026); age != 0 {
		t.Errorf("too few listens must give no age, got %d", age)
	}
	if age, mid, _ := listenAge(map[int]int{2030: 50, 1800: 50, 1990: 25}, 125, 2026); age != 0 || mid != 0 {
		t.Errorf("impossible years must not count: age %d mid %d", age, mid)
	}
}

func TestWrappedShowsListenAge(t *testing.T) {
	e := newEnv(t)
	e.login()
	start := time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC).Unix()
	var album int64
	for i := range 20 {
		l := store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: start + int64(i)*3600}
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		_, album, _, _, _ = e.st.FindNowPlaying(l)
	}
	if err := e.st.SetAlbumYear(album, 1999); err != nil {
		t.Fatal(err)
	}
	rr := e.do("GET", "/api/v1/wrapped?y=2025", nil, map[string]string{"X-Playtrail": "1"})
	var w wrapStats
	if err := json.Unmarshal(rr.Body.Bytes(), &w); err != nil || w.ListenAge != 2025-1999+18 || w.AgeYear != 1999 || w.AgeShare != 100 {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
}
