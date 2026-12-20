package server

import (
	"net/http"
	"slices"
	"strconv"
	"time"
)

func daySerial(t time.Time, loc *time.Location) int {
	y, m, d := t.In(loc).Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// streaks counts consecutive listening days: the current run (still alive if the last day is today or yesterday) and the longest ever.
func (s *Server) streaks(ts []int64) (current, longest int) {
	if len(ts) == 0 {
		return 0, 0
	}
	loc := s.loc()
	seen := make(map[int]struct{}, len(ts))
	for _, t := range ts {
		seen[daySerial(time.Unix(t, 0), loc)] = struct{}{}
	}
	days := make([]int, 0, len(seen))
	for d := range seen {
		days = append(days, d)
	}
	slices.Sort(days)
	today := daySerial(time.Now(), loc)
	for len(days) > 0 && days[len(days)-1] > today { // a listen stamped in the future must not end the current run
		days = days[:len(days)-1]
	}
	if len(days) == 0 {
		return 0, 0
	}
	run := 0
	prev := 0
	for i, d := range days {
		if i == 0 || d != prev+1 {
			run = 1
		} else {
			run++
		}
		longest = max(longest, run)
		prev = d
	}
	last := days[len(days)-1]
	if last < today-1 {
		return 0, longest
	}
	current = 1
	for i := len(days) - 2; i >= 0 && days[i] == days[i+1]-1; i-- {
		current++
	}
	return current, longest
}

// yearsSince lists the years from now back to the first listen, newest first (empty without listens).
func (s *Server) yearsSince(first int64, now time.Time) []int {
	years := []int{}
	if first == 0 {
		return years
	}
	loc := s.loc()
	for yy := now.Year(); yy >= time.Unix(first, 0).In(loc).Year(); yy-- {
		years = append(years, yy)
	}
	return years
}

func (s *Server) apiYear(w http.ResponseWriter, r *http.Request) {
	loc := s.loc()
	now := time.Now().In(loc)
	y := qInt(r, "y", now.Year())
	first := s.St.FirstListenTS()
	if first == 0 || y < 1970 || y > now.Year() {
		jsonOK(w, map[string]any{"year": y, "years": s.yearsSince(first, now), "total": 0})
		return
	}
	s.cachedJSON(w, "year:"+strconv.Itoa(y), func() (any, error) {
		from := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
		to := from.AddDate(1, 0, 0)
		f, t := from.Unix(), to.Unix()
		years := s.yearsSince(first, now)
		ts, err := s.St.Timestamps(f, t, 0, 0)
		if err != nil {
			return nil, err
		}
		months := make([]int, 12)
		days := map[int]struct{}{}
		for _, x := range ts {
			d := time.Unix(x, 0).In(loc)
			months[d.Month()-1]++
			days[daySerial(d, loc)] = struct{}{}
		}
		secs, err := s.St.Seconds(f, t, 0, 0)
		if err != nil {
			return nil, err
		}
		artists, err := s.St.TopBetween("artist", f, t, 5, 0)
		if err != nil {
			return nil, err
		}
		albums, err := s.St.TopBetween("album", f, t, 5, 0)
		if err != nil {
			return nil, err
		}
		tracks, err := s.St.TopBetween("track", f, t, 5, 0)
		if err != nil {
			return nil, err
		}
		summer, err := s.St.TopBetween("track", time.Date(y, 6, 1, 0, 0, 0, 0, loc).Unix(), time.Date(y, 9, 1, 0, 0, 0, 0, loc).Unix(), 1, 0)
		if err != nil {
			return nil, err
		}
		news, newCount, err := s.St.Discoveries(f, t, 5)
		if err != nil {
			return nil, err
		}
		fp, err := s.St.RangePlays(f, t, false, 1)
		if err != nil {
			return nil, err
		}
		lp, err := s.St.RangePlays(f, t, true, 1)
		if err != nil {
			return nil, err
		}
		return map[string]any{"year": y, "years": years, "total": len(ts), "seconds": secs, "activeDays": len(days), "months": months,
			"artists": artists, "albums": albums, "tracks": tracks, "summer": summer, "discoveries": news, "discoveryCount": newCount,
			"firstPlay": fp, "lastPlay": lp}, nil
	})
}

func (s *Server) deleteListen(w http.ResponseWriter, r *http.Request) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	tid, _ := strconv.ParseInt(r.PathValue("track"), 10, 64)
	ts, _ := strconv.ParseInt(r.PathValue("ts"), 10, 64)
	if err := s.St.DeleteListen(tid, ts); err != nil {
		jsonErr(w, 404, err.Error())
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) mergeAlbum(w http.ResponseWriter, r *http.Request) {
	var in struct{ Into int64 }
	if !decode(w, r, &in) {
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	fromID := pathID(r)
	oldImg := s.St.Image("album", fromID)
	if err := s.St.MergeAlbums(fromID, in.Into); err != nil {
		s.curateErr(w, "merge albums", err)
		return
	}
	if oldImg != "" && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, oldImg)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "into": in.Into})
}
