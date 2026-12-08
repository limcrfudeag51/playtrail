package server

import (
	"testing"
	"time"
)

func TestSinceDayIsMidnightInTheConfiguredZone(t *testing.T) {
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skip("no tzdata")
	}
	s := &Server{Cfg: Config{TZ: ams}}
	now := time.Now().In(ams)
	want := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ams).Unix()
	if got := s.since("day"); got != want {
		t.Fatalf("since(day) = %d, want midnight %d", got, want)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ams)
	if got := s.since("week"); got != today.AddDate(0, 0, -6).Unix() {
		t.Fatalf("week must cover the last 7 days including today, got %d", got)
	}
	if got := s.since("month"); got != today.AddDate(0, 0, -29).Unix() {
		t.Fatalf("month must cover the last 30 days including today, got %d", got)
	}
	if y := time.Unix(s.since("year"), 0).In(ams); y.YearDay() != 1 || y.Year() != now.Year() {
		t.Fatalf("year must start on 1 January, got %v", y)
	}
	if (&Server{}).since("all") != 0 {
		t.Fatal("all has no start")
	}
	(&Server{}).since("day") // nil zone must not panic
}
