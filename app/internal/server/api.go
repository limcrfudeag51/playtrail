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

var periodDays = map[string]int{"day": 1, "week": 7, "month": 30, "year": 365, "all": 0}

// since returns the start of a period in PLAYTRAIL_TZ: today, the last 7 or 30 days (including today, so
// Monday is never empty), or this year since 1 January.
func (s *Server) since(period string) int64 {
	day := s.startOfDay(time.Now())
	switch period {
	case "day":
		return day.Unix()
	case "week":
		return day.AddDate(0, 0, -6).Unix()
	case "month":
		return day.AddDate(0, 0, -29).Unix()
	case "year":
		return day.AddDate(0, 0, 1-day.YearDay()).Unix()
	}
	return 0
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
		name, display, avatar := "", "", ""
		if authed || !s.Cfg.LoginGate {
			name = s.username()
			display, avatar = s.St.Setting("profile_name", ""), s.St.Setting("avatar", "")
		}
		jsonOK(w, map[string]any{"authed": authed, "gate": s.Cfg.LoginGate, "username": name, "name": display, "avatar": avatar,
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
			s.cachedJSON(w, "library-counts:"+period, func() (any, error) { return s.St.PeriodCounts(s.since(period)) })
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
	s.cachedJSON(w, "home:"+p, func() (any, error) {
		from := s.since(p)
		total, err := s.St.Count(from)
		if err != nil {
			return nil, err
		}
		ta, err := s.ranked("artist", p, 5)
		if err != nil {
			return nil, err
		}
		tt, err := s.ranked("track", p, 5)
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

func (s *Server) ranked(kind, p string, limit int) ([]store.Item, error) {
	from := s.since(p)
	start := time.Unix(from, 0).In(s.loc())
	prev, end := start.AddDate(0, 0, -periodDays[p]), start
	now := time.Now().In(s.loc())
	switch p {
	case "day":
		end = now.AddDate(0, 0, -1)
	case "year":
		prev = start.AddDate(-1, 0, 0)
		end = now.AddDate(-1, 0, 0)
	}
	return s.shown(kind)(s.St.Rankings(kind, from, prev.Unix(), end.Unix(), limit))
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
	if r.URL.Query().Get("compare") == "1" {
		s.cachedJSON(w, "ranking:"+kind+":"+p+":"+strconv.Itoa(lim), func() (any, error) { return s.ranked(kind, p, lim) })
		return
	}
	s.cachedJSON(w, "top:"+kind+":"+p+":"+strconv.Itoa(lim), func() (any, error) { return s.shown(kind)(s.St.Top(kind, s.since(p), lim, 0)) })
}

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
	items, err := s.St.Climbers(kind, from.Unix(), end.Unix(), than.Unix(), thanEnd.Unix(), lim)
	if err != nil {
		s.Log.Error("climbers", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, items)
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
				return s.St.PeriodList(k, q, sort, s.since(p), limit, offset)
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
