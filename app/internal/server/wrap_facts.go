package server

import (
	"time"

	"playtrail/internal/store"
)

type rewindCover struct {
	AlbumID int64  `json:"albumId"`
	Image   string `json:"image"`
	Day     string `json:"day"`
}

type cardStats struct {
	First string `json:"first"`
	Month int    `json:"month"` // 0-based, earliest in a tie
}

type wrapFacts struct {
	ArtistCards    map[int64]cardStats `json:"artistCards,omitempty"`
	RewindCovers   []rewindCover       `json:"rewindCovers,omitempty"`
	DayParts       []int               `json:"dayParts"` // 0 silent; 1 night, 2 morning, 3 afternoon, 4 evening
	BusiestHours   [24]int             `json:"busiestHours"`
	Calendar       []int               `json:"calendar"`
	Weekdays       [7]int              `json:"weekdays"`
	QuietDay       string              `json:"quietDay"`
	QuietCount     int                 `json:"quietCount"`
	TopDay         string              `json:"topDay"`
	TopDayCount    int                 `json:"topDayCount"`
	StreakStart    string              `json:"streakStart"`
	StreakEnd      string              `json:"streakEnd"`
	Silence        int                 `json:"silence"`
	SilenceStart   string              `json:"silenceStart"`
	SilenceEnd     string              `json:"silenceEnd"`
	Once           *store.Play         `json:"once,omitempty"`
	OnceDay        string              `json:"onceDay"`
	Habit          *store.Play         `json:"habit,omitempty"`
	HabitHour      int                 `json:"habitHour"`
	HabitDays      int                 `json:"habitDays"`
	SessionSeconds int64               `json:"sessionSeconds"`
	SessionCount   int                 `json:"sessionCount"`
	SessionArtists int                 `json:"sessionArtists"`
	SessionDay     string              `json:"sessionDay"`
	SessionFirst   string              `json:"sessionFirst"`
	SessionLast    string              `json:"sessionLast"`
	SessionCovers  []store.Item        `json:"sessionCovers,omitempty"`
	LoyalID        int64               `json:"loyalId"`
	LoyalImage     string              `json:"loyalImage,omitempty"`
	Loyal          string              `json:"loyal"`
	LoyalMonths    int                 `json:"loyalMonths"`
	LoyalCount     int                 `json:"loyalCount"`
	Oldest         *store.DatedAlbum   `json:"oldest,omitempty"`
	Newest         *store.DatedAlbum   `json:"newest,omitempty"`
}

// Plays are sorted by timestamp. Use calendar days for gaps (including DST),
// elapsed seconds for sessions. Only gaps bracketed by two plays are observable.
func (w *wrapStats) facts(plays []store.Play, loc *time.Location, top int64) {
	if len(plays) == 0 {
		return
	}
	const format = "2006-01-02"
	first := time.Unix(plays[0].TS, 0).In(loc)
	start := time.Date(first.Year(), 1, 1, 0, 0, 0, 0, loc)
	w.Calendar = make([]int, start.AddDate(1, 0, -1).YearDay())
	w.DayParts = make([]int, len(w.Calendar))
	parts := make([][4]int, len(w.Calendar))
	type slot struct {
		track int64
		hour  int
	}
	type visits struct{ last, days int }
	habits := map[slot]visits{}
	type loyalty struct{ last, months, count int }
	artists := map[int64]loyalty{}
	counts := map[int64]int{}
	var prev, run, topToday, begin, bestStart, bestEnd int
	for i, p := range plays {
		t := time.Unix(p.TS, 0).In(loc)
		day := t.YearDay()
		if day != prev {
			if prev != 0 && day-prev-1 > w.Silence {
				w.Silence = day - prev - 1
				w.SilenceStart = start.AddDate(0, 0, prev).Format(format)
				w.SilenceEnd = t.AddDate(0, 0, -1).Format(format)
			}
			if day != prev+1 {
				run = 0
			}
			run++
			if run > w.LongestStreak {
				w.LongestStreak = run
				w.StreakStart = t.AddDate(0, 0, 1-run).Format(format)
				w.StreakEnd = t.Format(format)
			}
			prev, topToday = day, 0
		}
		w.Calendar[day-1]++
		part := 0
		switch h := t.Hour(); {
		case h >= 18:
			part = 3
		case h >= 12:
			part = 2
		case h >= 5:
			part = 1
		}
		parts[day-1][part]++
		if t.Format(format) == w.BusiestDay {
			w.BusiestHours[t.Hour()]++
		}
		w.Weekdays[t.Weekday()]++
		if p.TrackID == top {
			topToday++
			if topToday > w.TopDayCount {
				w.TopDayCount, w.TopDay = topToday, t.Format(format)
			}
		}
		counts[p.TrackID]++
		k := slot{p.TrackID, t.Hour()}
		v := habits[k]
		if v.last != day {
			v.last = day
			v.days++
			habits[k] = v
			if v.days >= 2 && v.days > w.HabitDays {
				w.HabitDays, w.HabitHour, w.Habit = v.days, t.Hour(), &plays[i]
			}
		}
		for _, ar := range p.Ar {
			a := artists[ar.ID]
			a.count++
			if a.last != int(t.Month()) {
				a.months++
				a.last = int(t.Month())
			}
			artists[ar.ID] = a
			if a.months > w.LoyalMonths || a.months == w.LoyalMonths && a.count > w.LoyalCount {
				w.LoyalID = ar.ID
				w.Loyal, w.LoyalMonths, w.LoyalCount = ar.Title, a.months, a.count
			}
		}
		if i > 0 && p.TS-plays[i-1].TS > 1800 {
			begin = i
		}
		if span := p.TS - plays[begin].TS; span > w.SessionSeconds {
			bestStart, bestEnd, w.SessionSeconds = begin, i, span
		}
	}
	w.RewindCovers = rewindCovers(plays, loc)
	if w.SessionSeconds > 0 {
		w.SessionFirst, w.SessionLast = plays[bestStart].Title, plays[bestEnd].Title
		w.SessionDay = time.Unix(plays[bestStart].TS, 0).In(loc).Format(format)
		w.SessionCount = bestEnd - bestStart + 1
		seen := map[int64]bool{}
		covers := map[int64]bool{}
		for _, p := range plays[bestStart : bestEnd+1] {
			if p.Image != "" && len(w.SessionCovers) < 3 && !covers[p.AlbumID] {
				covers[p.AlbumID] = true
				w.SessionCovers = append(w.SessionCovers, store.Item{ID: p.AlbumID, Title: p.Title, Image: p.Image})
			}
			for _, a := range p.Ar {
				seen[a.ID] = true
			}
		}
		w.SessionArtists = len(seen)
	}
	for i, p := range plays {
		if counts[p.TrackID] == 1 {
			w.Once = &plays[i]
			w.OnceDay = time.Unix(p.TS, 0).In(loc).Format(format)
			break
		}
	}
	for i, n := range w.Calendar {
		if n > 0 && (w.QuietCount == 0 || n < w.QuietCount) {
			w.QuietCount, w.QuietDay = n, start.AddDate(0, 0, i).Format(format)
		}
	}
	// Keep the earlier part of the day on ties, matching the demo.
	for day, counts := range parts {
		best := 0
		for i, n := range counts {
			if n > best {
				best = n
				w.DayParts[day] = i + 1
			}
		}
	}

}

// Prefer a different album in each of twelve time windows. Fill gaps in sparse
// histories with other albums, then emit the selected plays in reverse order.
func rewindCovers(plays []store.Play, loc *time.Location) []rewindCover {
	if len(plays) == 0 {
		return nil
	}
	const limit = 12
	start := plays[0].TS
	span := plays[len(plays)-1].TS - start + 1
	var used [limit]bool
	chosen := make(map[int64]int, limit)
	for pass := 0; pass < 2 && len(chosen) < limit; pass++ {
		for i := len(plays) - 1; i >= 0 && len(chosen) < limit; i-- {
			p := plays[i]
			if _, exists := chosen[p.AlbumID]; exists || p.AlbumID == 0 || p.Image == "" {
				continue
			}
			window := (p.TS - start) * limit / span
			if pass == 0 && used[window] {
				continue
			}
			used[window] = true
			chosen[p.AlbumID] = i
		}
	}
	var covers []rewindCover
	for i := len(plays) - 1; i >= 0; i-- {
		p := plays[i]
		if index, ok := chosen[p.AlbumID]; ok && index == i {
			covers = append(covers, rewindCover{AlbumID: p.AlbumID, Image: p.Image, Day: time.Unix(p.TS, 0).In(loc).Format("2006-01-02")})
		}
	}
	return covers
}

// Match the same ranked artists as /year, including ties and collaborations.
func (w *wrapStats) artistCards(plays []store.Play, top []store.Item, loc *time.Location) {
	type tally struct {
		first   string
		monthly [12]int
	}
	counts := make(map[int64]*tally, len(top))
	for _, a := range top {
		counts[a.ID] = &tally{}
	}
	for _, p := range plays {
		for _, ref := range p.Ar {
			if c := counts[ref.ID]; c != nil {
				t := time.Unix(p.TS, 0).In(loc)
				if c.first == "" {
					c.first = t.Format("2006-01-02")
				}
				c.monthly[t.Month()-1]++
			}
		}
	}
	w.ArtistCards = make(map[int64]cardStats, len(top))
	for id, c := range counts {
		if c.first == "" {
			continue
		}
		best := 0
		for i, n := range c.monthly {
			if n > c.monthly[best] {
				best = i
			}
		}
		w.ArtistCards[id] = cardStats{First: c.first, Month: best}
	}
}
