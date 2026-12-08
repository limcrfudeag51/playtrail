package server

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

// Day-bucketing happens in Go so that daylight-saving days (23/25 h) are counted correctly.
func (s *Server) startOfDay(t time.Time) time.Time {
	loc := s.loc()
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func (s *Server) apiMonthly(w http.ResponseWriter, r *http.Request) {
	artist := int64(qInt(r, "artist", 0))
	if artist < 0 {
		jsonErr(w, 404, "Not found")
		return
	}
	if artist > 0 {
		var exists int
		if err := s.St.DB.QueryRow(`SELECT 1 FROM artists WHERE id=?`, artist).Scan(&exists); err != nil {
			if err == sql.ErrNoRows {
				jsonErr(w, 404, "Not found")
				return
			}
			jsonErr(w, 500, "Something went wrong")
			return
		}
	}
	s.cachedJSON(w, "monthly:"+strconv.FormatInt(artist, 10), func() (any, error) {
		loc := s.loc()
		now := time.Now().In(loc)
		first := time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, loc)
		ts, err := s.St.Timestamps(first.Unix(), now.Add(24*time.Hour).Unix(), artist, 0)
		if err != nil {
			return nil, err
		}
		counts := make([]int, 12)
		for _, t := range ts {
			m := time.Unix(t, 0).In(loc)
			i := (m.Year()-first.Year())*12 + int(m.Month()) - int(first.Month())
			if i >= 0 && i < 12 {
				counts[i]++
			}
		}
		return map[string]any{"from": first.Format("2006-01"), "counts": counts}, nil
	})
}

// apiHeatmap returns per-day counts for the last 26 weeks, aligned so the client can draw a Monday-first grid.
func (s *Server) apiHeatmap(w http.ResponseWriter, r *http.Request) {
	s.cachedJSON(w, "heatmap", func() (any, error) {
		today := s.startOfDay(time.Now())
		first := today.AddDate(0, 0, -26*7+1)
		ts, err := s.St.Timestamps(first.Unix(), today.AddDate(0, 0, 1).Unix(), 0, 0)
		if err != nil {
			return nil, err
		}
		counts := make([]int, 26*7)
		for _, t := range ts {
			i := int(s.startOfDay(time.Unix(t, 0)).Sub(first).Hours()/24 + 0.5)
			if i >= 0 && i < len(counts) {
				counts[i]++
			}
		}
		return map[string]any{"from": first.Format("2006-01-02"), "counts": counts}, nil
	})
}
