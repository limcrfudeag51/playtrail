package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/store"
)

var periodDays = map[string]int{"day": 1, "week": 7, "month": 30, "quarter": 90, "year": 365, "all": 0}

// calendar reads ?calendar=mon or sun: count the calendar week, starting on that day, and the calendar month.
// Anything else is "": the last 7 or 30 days.
func calendar(r *http.Request) string {
	if c := r.URL.Query().Get("calendar"); c == "mon" || c == "sun" {
		return c
	}
	return ""
}

// since returns the start of a period in PLAYTRAIL_TZ, see periodStart; 0 for all.
func (s *Server) since(period, cal string) int64 {
	if start := periodStart(s.startOfDay(time.Now()), period, cal); !start.IsZero() {
		return start.Unix()
	}
	return 0
}

// periodStart returns the first day of the period that day is in: today, the last 7, 30 or 90 days
// (including today, so Monday is never empty) or with cal the calendar week or month, or this year since 1 January.
func periodStart(day time.Time, period, cal string) time.Time {
	switch period {
	case "day":
		return day
	case "week":
		switch cal {
		case "mon":
			return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
		case "sun":
			return day.AddDate(0, 0, -int(day.Weekday()))
		}
		return day.AddDate(0, 0, -6)
	case "month":
		if cal != "" {
			return day.AddDate(0, 0, 1-day.Day())
		}
		return day.AddDate(0, 0, -29)
	case "quarter":
		return day.AddDate(0, 0, -89)
	case "year":
		return day.AddDate(0, 0, 1-day.YearDay())
	}
	return time.Time{}
}

// periodBefore returns what a period that began at start is compared with. One that is still running (today, a
// calendar week or month, this year) is compared with the one before it up to the same moment.
func periodBefore(start, now time.Time, period, cal string) (from, to time.Time) {
	switch {
	case period == "day":
		return start.AddDate(0, 0, -1), now.AddDate(0, 0, -1)
	case period == "week" && cal != "":
		return start.AddDate(0, 0, -7), now.AddDate(0, 0, -7)
	case period == "month" && cal != "":
		to = now.AddDate(0, -1, 0)
		if to.After(start) { // 31 March: February has no such day, so all of it counts
			to = start
		}
		return start.AddDate(0, -1, 0), to
	case period == "year":
		return start.AddDate(-1, 0, 0), now.AddDate(-1, 0, 0)
	}
	return start.AddDate(0, 0, -periodDays[period]), start
}

func qInt(r *http.Request, k string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(k)); err == nil {
		return v
	}
	return def
}

func pathID(r *http.Request) int64 { id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64); return id }

// cachedJSON serves an aggregate from the version-keyed cache.
func (s *Server) cachedJSON(w http.ResponseWriter, key string, build func() (any, error)) {
	b, err := s.cached(key, build)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			jsonErr(w, 404, "Not found")
			return
		}
		s.Log.Error("query", "key", key, "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func (s *Server) routesAPI(mux *http.ServeMux) {
	r := func(path string, h http.HandlerFunc) { mux.HandleFunc("GET /api/v1/"+path, s.readable(h)) }
	mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, req *http.Request) {
		authed := s.authed(req)
		name, avatar := "", ""
		var grids *homeGrids
		if authed || !s.Cfg.LoginGate {
			name = s.username()
			avatar = s.St.Setting("avatar", "")
			g := s.homeGrids()
			grids = &g
		}
		jsonOK(w, map[string]any{"authed": authed, "gate": s.Cfg.LoginGate, "username": name, "avatar": avatar, "grids": grids,
			"admin": authed && s.isAdmin(), "multi": s.hub != nil && s.hub.multi(), "sso": s.oidcName(), "updates": !s.Cfg.DisableUpdates && !s.Cfg.Offline, "checks": authed && s.isAdmin() && s.May("github"), "version": Version})
	})
	mux.HandleFunc("POST /api/v1/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/logout", s.handleLogout)
	mux.HandleFunc("POST /api/v1/oidc/start", s.oidcStart)
	mux.HandleFunc("GET "+oidcCallback, s.oidcReturn)
	mux.HandleFunc("GET /api/v1/wall", s.wallCount) // open before login: see wall.go
	mux.HandleFunc("GET /api/v1/wall/{i}", s.wallImage)
	r("now", func(w http.ResponseWriter, _ *http.Request) {
		n, _ := s.St.Now()
		if n != nil && s.Players.Paused(n.Sub, n.Title) {
			n = nil // paused in the player: do not show as "now"
		}
		jsonOK(w, map[string]any{"now": n, "ver": s.ver.Load()}) // ver goes up on every change, so the page knows when to reload the list
	})
	r("home", s.apiHome)
	mux.HandleFunc("GET /api/v1/foryou", s.requireLogin(s.apiForYou, false)) // also on a public profile
	r("counts", func(w http.ResponseWriter, r *http.Request) {
		if period := r.URL.Query().Get("period"); period != "" {
			if _, ok := periodDays[period]; !ok {
				jsonErr(w, 400, "invalid period")
				return
			}
			cal := calendar(r)
			s.cachedJSON(w, "library-counts:"+period+":"+cal, func() (any, error) { return s.St.PeriodCounts(s.since(period, cal)) })
			return
		}
		g, err := s.homeGlobal()
		if err != nil {
			jsonErr(w, 500, "counting failed")
			return
		}
		jsonOK(w, g.Counts)
	})
	r("year", s.apiYear)
	r("year/month", s.apiYearMonth)
	r("climbers", s.apiClimbers)
	r("wrapped", s.apiWrapped)
	r("top", s.apiTop)
	r("history", s.apiHistory)
	r("monthly", s.apiMonthly)
	r("heatmap", s.apiHeatmap)
	r("apps", func(w http.ResponseWriter, _ *http.Request) {
		s.cachedJSON(w, "apps", func() (any, error) { return s.St.Clients() })
	})
	r("artists", s.apiList("artist"))
	r("albums", s.apiList("album"))
	r("tracks", s.apiList("track"))
	r("search", s.apiSearch)
	r("artist/{id}", s.apiArtist)
	r("artist/{id}/similar", s.apiSimilar)
	r("album/{id}", s.apiAlbum)
	mux.HandleFunc("GET /img/{id}/{size}", s.readable(s.serveImage))
	s.routesAdmin(mux)
}

type homeGlobal struct {
	Counts     map[string]int `json:"counts"`
	Streak     int            `json:"streak"`
	BestStreak int            `json:"bestStreak"`
}

func (s *Server) homeGlobal() (homeGlobal, error) {
	b, err := s.cached("home:global", func() (any, error) {
		l, a, al, t, err := s.St.Counts()
		if err != nil {
			return nil, err
		}
		all, err := s.St.Timestamps(0, 1<<62, 0, 0)
		if err != nil {
			return nil, err
		}
		cur, best := s.streaks(all)
		return homeGlobal{
			Counts:     map[string]int{"listens": l, "artists": a, "albums": al, "tracks": t},
			Streak:     cur,
			BestStreak: best,
		}, nil
	})
	if err != nil {
		return homeGlobal{}, err
	}
	var out homeGlobal
	err = json.Unmarshal(b, &out)
	return out, err
}

func (s *Server) apiHome(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("period")
	if _, ok := periodDays[p]; !ok {
		p = "week"
	}
	cal := calendar(r)
	s.cachedJSON(w, "home:"+p+":"+cal, func() (any, error) {
		from := s.since(p, cal)
		total, err := s.St.Count(from)
		if err != nil {
			return nil, err
		}
		ta, err := s.shown("artist")(s.ranked("artist", p, cal, 5))
		if err != nil {
			return nil, err
		}
		tt, err := s.shown("track")(s.ranked("track", p, cal, 5))
		if err != nil {
			return nil, err
		}
		tal, err := s.shown("album")(s.St.Top("album", from, 8, 0))
		if err != nil {
			return nil, err
		}
		rec, err := s.St.Recent(40, 0, 0)
		if err != nil {
			return nil, err
		}
		secs, err := s.St.Seconds(from, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		g, err := s.homeGlobal()
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"period": p, "total": total, "seconds": secs,
			"streak": g.Streak, "bestStreak": g.BestStreak,
			"topArtists": ta, "topTracks": tt, "topAlbums": tal, "recent": rec,
			"counts": g.Counts,
		}, nil
	})
}

func (s *Server) ranked(kind, p, cal string, limit int) ([]store.Item, error) {
	from := s.since(p, cal)
	prev, end := periodBefore(time.Unix(from, 0).In(s.loc()), time.Now().In(s.loc()), p, cal)
	return s.St.Rankings(kind, from, 1<<62, prev.Unix(), end.Unix(), limit)
}

// chosenPeriod returns the calendar day, week, month or year that day is in, and what to compare it with: all of the
// one before, or while it is still running that one up to the same moment.
func chosenPeriod(day, now time.Time, period, cal string) (from, to, prev, prevTo time.Time) {
	if cal == "" {
		cal = "mon"
	}
	from = periodStart(day, period, cal)
	years, months, days := map[string]int{"year": 1}[period], map[string]int{"month": 1}[period], map[string]int{"day": 1, "week": 7}[period]
	to, prev, prevTo = from.AddDate(years, months, days), from.AddDate(-years, -months, -days), from
	if to.After(now) {
		prev, prevTo = periodBefore(from, now, period, cal)
	}
	return from, to, prev, prevTo
}

func (s *Server) apiTop(w http.ResponseWriter, r *http.Request) {
	kind, p := r.URL.Query().Get("kind"), r.URL.Query().Get("period")
	if kind != "artist" && kind != "album" && kind != "track" {
		jsonErr(w, 400, "kind must be artist, album or track")
		return
	}
	if _, ok := periodDays[p]; !ok {
		p = "week"
	}
	lim := qInt(r, "limit", 15)
	if lim < 1 || lim > 200 {
		lim = 15
	}
	off, cal := chartOffset(r), calendar(r)
	if day := r.URL.Query().Get("from"); day != "" { // a day in the period the visitor picked: ?period=month&from=2026-11-01
		now := time.Now().In(s.loc())
		d, err := time.ParseInLocation("2006-01-02", day, s.loc())
		if err != nil || d.After(now) || (p != "day" && p != "week" && p != "month" && p != "year") {
			jsonErr(w, 400, "invalid period")
			return
		}
		from, to, prev, prevTo := chosenPeriod(d, now, p, cal)
		key := strings.Join([]string{kind, p, cal, from.Format("2006-01-02")}, ":")
		if to.After(now) {
			key += ":" + now.Format("15:04") // a period that still runs is compared up to this moment
		}
		items, err := s.chartPart(key, off, lim, func(n int) ([]store.Item, error) {
			return s.St.Rankings(kind, from.Unix(), to.Unix(), prev.Unix(), prevTo.Unix(), n)
		})
		if err != nil {
			s.Log.Error("ranking of a chosen period", "err", err)
			jsonErr(w, 500, "Something went wrong")
			return
		}
		jsonOK(w, items)
		return
	}
	part := kind + ":" + p + ":" + cal + ":" + strconv.Itoa(off) + "+" + strconv.Itoa(lim)
	if r.URL.Query().Get("compare") == "1" {
		s.cachedJSON(w, "ranking:"+part, func() (any, error) {
			return s.shown(kind)(s.chartPart("compare:"+kind+":"+p+":"+cal, off, lim, func(n int) ([]store.Item, error) { return s.ranked(kind, p, cal, n) }))
		})
		return
	}
	s.cachedJSON(w, "top:"+part, func() (any, error) {
		return s.shown(kind)(s.chartPart("top:"+kind+":"+p+":"+cal, off, lim, func(n int) ([]store.Item, error) { return s.St.Top(kind, s.since(p, cal), n, 0) }))
	})
}

// chartOffset reads ?offset=, for charts that load a part at a time.
func chartOffset(r *http.Request) int { return min(max(qInt(r, "offset", 0), 0), 10_000_000) }

// chartBlock: how many places further down a chart are worked out in one go.
const chartBlock = 500

// chartPart returns lim places of a chart after the first off. Every part needs all places above it, so whoever scrolls on gets a
// block of 500 worked out once instead of the whole chart again for each hundred. The first part stays as light as it was.
func (s *Server) chartPart(key string, off, lim int, rank func(n int) ([]store.Item, error)) ([]store.Item, error) {
	start := off - off%chartBlock
	if off == 0 || off+lim > start+chartBlock {
		items, err := rank(off + lim)
		return after(items, off), err
	}
	b, err := s.cached("block:"+key+":"+strconv.Itoa(start), func() (any, error) {
		items, err := rank(start + chartBlock)
		return after(items, start), err
	})
	if err != nil {
		return nil, err
	}
	items := []store.Item{}
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	items = after(items, off-start)
	return items[:min(lim, len(items))], nil
}

// after drops the first n of a chart. They are counted first, because a place in the chart depends on all above it.
func after(items []store.Item, n int) []store.Item { return items[min(n, len(items)):] }

// apiClimbers compares two days, weeks or months that the visitor picked: ?unit=month&from=2026-12-01&than=2026-11-01.
func (s *Server) apiClimbers(w http.ResponseWriter, r *http.Request) {
	q, loc := r.URL.Query(), s.loc()
	kind, unit := q.Get("kind"), q.Get("unit")
	months, days := map[string]int{"month": 1}[unit], map[string]int{"day": 1, "week": 7}[unit]
	from, err1 := time.ParseInLocation("2006-01-02", q.Get("from"), loc)
	than, err2 := time.ParseInLocation("2006-01-02", q.Get("than"), loc)
	now := time.Now().In(loc)
	if (kind != "artist" && kind != "album" && kind != "track") || months+days == 0 || err1 != nil || err2 != nil || from.After(now) || than.After(now) {
		jsonErr(w, 400, "invalid comparison")
		return
	}
	end, thanEnd := from.AddDate(0, months, days), than.AddDate(0, months, days)
	if start := max(from.Unix(), than.Unix()); now.Before(time.Unix(start, 0).In(loc).AddDate(0, months, days)) { // one is still running: count both up to the same moment
		y, m, d := time.Unix(start, 0).In(loc).Date()
		passed := now.YearDay() - time.Date(y, m, d, 0, 0, 0, 0, loc).YearDay()
		if passed < 0 { // a week over New Year
			passed += time.Date(y, 12, 31, 0, 0, 0, 0, loc).YearDay()
		}
		cut := func(t, end time.Time) time.Time {
			y, m, d := t.Date()
			c := time.Date(y, m, d+passed, now.Hour(), now.Minute(), now.Second()+1, 0, loc)
			if c.After(end) {
				return end
			}
			return c
		}
		end, thanEnd = cut(from, end), cut(than, thanEnd)
	}
	lim := qInt(r, "limit", 25)
	if lim < 1 || lim > 200 {
		lim = 25
	}
	off := chartOffset(r)
	items, err := s.St.Climbers(kind, from.Unix(), end.Unix(), than.Unix(), thanEnd.Unix(), off+lim)
	if err != nil {
		s.Log.Error("climbers", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, after(items, off))
}

// apiHistory lists listens, newest first: everything, ?q= for a song, artist or album, or ?of= for one track.
// ts and track say after which listen to go on.
func (s *Server) apiHistory(w http.ResponseWriter, r *http.Request) {
	ts, _ := strconv.ParseInt(r.URL.Query().Get("ts"), 10, 64)
	tr, _ := strconv.ParseInt(r.URL.Query().Get("track"), 10, 64)
	of, _ := strconv.ParseInt(r.URL.Query().Get("of"), 10, 64)
	q := []rune(strings.TrimSpace(r.URL.Query().Get("q")))
	if of > 0 || len(q) > 0 {
		rows, n, err := s.St.FindListens(string(q[:min(len(q), 100)]), max(of, 0), qInt(r, "limit", 60), ts, tr)
		if err != nil {
			s.Log.Error("history search", "err", err)
			jsonErr(w, 500, "Something went wrong")
			return
		}
		jsonOK(w, map[string]any{"items": rows, "total": n})
		return
	}
	rows, err := s.St.Recent(qInt(r, "limit", 60), ts, tr)
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	n, _ := s.St.Count(0)
	jsonOK(w, map[string]any{"items": rows, "total": n})
}

func (s *Server) apiList(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		list := s.St.ListSorted
		if p := r.URL.Query().Get("period"); p != "" {
			if _, ok := periodDays[p]; !ok {
				jsonErr(w, 400, "invalid period")
				return
			}
			list = func(k, q, sort string, limit, offset int) ([]store.Item, error) {
				return s.St.PeriodList(k, q, sort, s.since(p, calendar(r)), limit, offset)
			}
		}
		rows, err := s.shown(kind)(list(kind, q, r.URL.Query().Get("sort"), qInt(r, "limit", 60), qInt(r, "offset", 0)))
		if err != nil {
			jsonErr(w, 500, "Something went wrong")
			return
		}
		jsonOK(w, rows)
	}
}

func (s *Server) apiSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if r := []rune(q); len(r) > 100 {
		q = string(r[:100]) // cut on letters, not bytes, so no half character is left
	}
	hits, err := s.St.Search(q, 6)
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, hits)
}

func (s *Server) apiArtist(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		jsonErr(w, 404, "Not found")
		return
	}
	s.cachedJSON(w, "artist:"+strconv.FormatInt(id, 10), func() (any, error) { return s.St.GetArtist(id) })
}

func (s *Server) apiAlbum(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id <= 0 {
		jsonErr(w, 404, "Not found")
		return
	}
	s.triggerDiscs(id)
	s.cachedJSON(w, "album:"+strconv.FormatInt(id, 10), func() (any, error) {
		al, err := s.St.GetAlbum(id)
		if err != nil {
			return nil, err
		}
		return albumOut{Album: al, Discs: s.albumDiscs(al)}, nil
	})
}
