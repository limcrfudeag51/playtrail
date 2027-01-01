package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// Genres come from the tags people give an artist on Last.fm or ListenBrainz. Off until switched on, as those get to
// know your artists that way.

const (
	genreBatch   = 90 // per round of RunFollow (two minutes), one a second
	genreMax     = 5  // per artist
	genreWeight  = 10 // the best fitting tag of an artist has 100
	genreRefresh = 180 * 24 * time.Hour
	genreOwnMax  = 20 // that a user can give an artist
	genreLen     = 40
)

var genrePause = time.Second // between two requests

// notGenre: what listeners also use tags for.
var notGenre = regexp.MustCompile(`favou?rite|seen live|vocalist|singers?$|listeners|awesome|beautiful|\b(i|my|me|best|sexy|love|loved|amazing|good|great|cool|epic|spotify|all|overrated|underrated|check out)\b|^(19|20)?\d0'?s$|^\d+$`)

// places, by GenreKey: where an artist is from is no genre. "Swedish death metal" still is one.
var places = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(`african american usa us argentina argentinian asian australia australian austria austrian belgian belgium
		brasil brazil brazilian british uk england english canada canadian chile chilean china chinese colombia colombian croatia croatian
		czech danish denmark dutch netherlands estonia estonian europe european faroeislands faroese finland finnish suomi suomalainen france french
		german germany deutsch greece greek hungarian hungary iceland icelandic india indian indonesia indonesian ireland irish israel israeli
		italian italy italiano jamaica jamaican japan japanese korea korean southkorea latvia latvian lithuania lithuanian mexican mexico newzealand
		nordic norway norwegian philippines poland polish polskie portugal portuguese romania romanian russia russian scandinavia scandinavian
		scotland scottish serbia serbian slovakia slovenia slovenian southafrica southafrican spain spanish sverige sweden swedish swiss switzerland
		taiwan thai turkey turkish ukraine ukrainian wales welsh berlin chicago detroit london losangeles newyork nyc seattle texas california helsinki stockholm`) {
		m[p] = true
	}
	return m
}()

type genreTag struct {
	Name  string      `json:"name"`
	Count json.Number `json:"count"` // 0 to 100
}

// genreSource is a service that knows genres. Its switch is the setting <pre>_genres, "1" is on.
type genreSource struct {
	follower
	need func(s *Server) string // what keeps it from being asked, for the user to read; empty when nothing does
	tags func(s *Server, ctx context.Context, a store.Item) ([]genreTag, error)
}

// genreSources in the order they are asked; the next one only when the one before does not know the artist.
var genreSources = []genreSource{{fmFollow, fmGenresNeed, fmTags}, {lbFollow, lbGenresNeed, lbTags}}

func (g genreSource) on(s *Server) bool {
	return s.St.Setting(g.k("genres"), "") == "1" && g.need(s) == ""
}

func fmGenresNeed(s *Server) string {
	if s.fmKey() == "" {
		return "Enter a Last.fm API key."
	}
	if !s.May(fmFollow.path) {
		return offMsg
	}
	return ""
}

// genresIn picks the genres out of the tags of an artist, which come best fitting first.
func genresIn(artist string, tags []genreTag) []store.Genre {
	out, seen := []store.Genre{}, map[string]bool{"": true, store.GenreKey(artist): true}
	for _, t := range tags {
		name := strings.ToLower(strings.Join(strings.Fields(t.Name), " "))
		key := store.GenreKey(name)
		weight, _ := t.Count.Int64()
		if weight < genreWeight || len(name) > genreLen || seen[key] || places[key] || notGenre.MatchString(name) {
			continue
		}
		seen[key] = true
		if out = append(out, store.Genre{Key: key, Name: name, Weight: int(weight)}); len(out) == genreMax {
			break
		}
	}
	return out
}

func (s *Server) genresOn() bool {
	return slices.ContainsFunc(genreSources, func(g genreSource) bool { return g.on(s) })
}

// lookupGenres looks up the next artists; a service that does not answer ends the round.
func (s *Server) lookupGenres(ctx context.Context) {
	if !s.genresOn() {
		return
	}
	if _, busy := s.following.LoadOrStore("genres", true); busy {
		return
	}
	defer s.following.Delete("genres")
	todo, err := s.St.WithoutGenres(time.Now().Add(-genreRefresh).Unix(), genreBatch)
	if err != nil {
		s.Log.Error("genres", "err", err)
		return
	}
	done := 0
	for _, a := range todo {
		if !s.genresOn() {
			break
		}
		genres, err := s.findGenres(ctx, a)
		if err != nil {
			s.Log.Warn("genres", "err", err)
			break
		}
		s.RestoreMu.RLock()
		err = s.St.SetGenres(a.ID, a.Title, time.Now().Unix(), genres)
		s.RestoreMu.RUnlock()
		if err != nil {
			s.Log.Error("genres", "err", err)
			break
		}
		if done++; !sleepCtx(ctx, genrePause) {
			break
		}
	}
	if done > 0 {
		s.Changed()
	}
}

// findGenres asks the services that are switched on, until one knows genres of the artist.
func (s *Server) findGenres(ctx context.Context, a store.Item) ([]store.Genre, error) {
	for _, g := range genreSources {
		if !g.on(s) {
			continue
		}
		tags, err := g.tags(s, ctx, a)
		if err != nil {
			return nil, err
		}
		if out := genresIn(a.Title, tags); len(out) > 0 {
			return out, nil
		}
	}
	return []store.Genre{}, nil
}

// fmTags asks Last.fm for the tags of an artist; none when it does not know the artist.
func fmTags(s *Server, ctx context.Context, a store.Item) ([]genreTag, error) {
	q := url.Values{"method": {"artist.getTopTags"}, "artist": {a.Title}, "autocorrect": {"1"}, "api_key": {s.fmKey()}, "format": {"json"}}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return nil, errors.New("Could not reach Last.fm.") // never the error itself: its URL holds the key
	}
	defer res.Body.Close()
	var body struct {
		Error int `json:"error"`
		Top   struct {
			Tag json.RawMessage `json:"tag"`
		} `json:"toptags"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body) != nil {
		return nil, errFMBusy
	}
	switch body.Error {
	case 0:
	case 6: // unknown artist
		return nil, nil
	case 29, 8, 11, 16:
		return nil, errFMBusy
	default:
		return nil, errFMKey
	}
	// Last.fm sends a single tag as an object instead of a list
	var tags []genreTag
	if raw := body.Top.Tag; strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		var t genreTag
		err = json.Unmarshal(raw, &t)
		tags = []genreTag{t}
	} else if len(raw) > 0 {
		err = json.Unmarshal(raw, &tags)
	}
	return tags, err
}

func (s *Server) apiGenres(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	if _, ok := periodDays[period]; period != "" && !ok {
		jsonErr(w, 400, "invalid period")
		return
	}
	cal := calendar(r)
	s.cachedJSON(w, "genres:"+period+":"+cal, func() (any, error) {
		items, err := s.St.Genres(s.since(period, cal), 200)
		return map[string]any{"items": items, "on": s.genresOn(), "key": s.fmKey() != ""}, err
	})
}

func (s *Server) apiGenre(w http.ResponseWriter, r *http.Request) {
	period, key := r.URL.Query().Get("period"), store.GenreKey(r.PathValue("key"))
	if _, ok := periodDays[period]; period != "" && !ok {
		jsonErr(w, 400, "invalid period")
		return
	}
	cal := calendar(r)
	s.cachedJSON(w, "genre:"+period+":"+cal+":"+key, func() (any, error) { return s.St.GetGenre(key, s.since(period, cal)) })
}

func (s *Server) setGenres(g genreSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if !decode(w, r, &in) {
			return
		}
		v := "0"
		if in.On {
			if msg := g.need(s); msg != "" {
				jsonErr(w, 409, msg)
				return
			}
			v = "1"
		}
		err := s.St.SetSetting(g.k("genres"), v)
		if err == nil && in.On {
			err = s.St.ForgetNoGenres() // this service may know them
		}
		if err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
		s.Changed()
		if in.On {
			s.jobs.Go(func() { s.lookupGenres(s.Ctx()) })
		}
		jsonOK(w, map[string]any{"ok": true})
	}
}

// setOwnGenres stores the genres the user gives an artist; without names it goes back to those that are looked up.
func (s *Server) setOwnGenres(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Names []string `json:"names"`
	}
	if !decode(w, r, &in) {
		return
	}
	var own []store.Genre
	if in.Names != nil {
		own = []store.Genre{}
	}
	seen := map[string]bool{}
	for _, n := range in.Names {
		name := strings.ToLower(strings.Join(strings.Fields(n), " "))
		key := store.GenreKey(name)
		if key == "" || utf8.RuneCountInString(name) > genreLen {
			jsonErr(w, 400, "A genre has 1 to 40 characters")
			return
		}
		if !seen[key] {
			seen[key] = true
			own = append(own, store.Genre{Key: key, Name: name, Weight: genreOwnMax - len(own)})
		}
	}
	if len(own) > genreOwnMax {
		jsonErr(w, 400, "An artist can have 20 genres at most")
		return
	}
	s.RestoreMu.RLock()
	err := s.St.SetOwnGenres(pathID(r), own)
	s.RestoreMu.RUnlock()
	if errors.Is(err, sql.ErrNoRows) {
		jsonErr(w, 404, "Not found")
		return
	}
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	if own == nil {
		s.jobs.Go(func() { s.lookupGenres(s.Ctx()) })
	}
	jsonOK(w, map[string]any{"ok": true})
}
