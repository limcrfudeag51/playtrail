package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"playtrail/internal/store"
)

// wrapApp is one listening app with how often it was used in the year.
type wrapApp struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// wrapStats holds what "Playtrail Rewind" shows on top of the year overview.
type wrapStats struct {
	wrapFacts
	Hours         []int       `json:"hours"`         // listens per hour of the day (local time)
	Apps          []wrapApp   `json:"apps"`          // most used first; listens without an app are left out
	BusiestDay    string      `json:"busiestDay"`    // YYYY-MM-DD
	BusiestCount  int         `json:"busiestCount"`  //
	Repeat        *store.Play `json:"repeat"`        // the track played most often on a single day
	RepeatCount   int         `json:"repeatCount"`   //
	RepeatDay     string      `json:"repeatDay"`     //
	LongestStreak int         `json:"longestStreak"` // consecutive listening days within the year
	TopTrackMonth int         `json:"topTrackMonth"` // 0-11: the month the given track was played most, -1 without it
	ListenAge     int         `json:"listenAge"`     // see listenAge; 0 when too few release years are known
	AgeYear       int         `json:"ageYear"`       // the average release year of what was played
	AgeShare      int         `json:"ageShare"`      // % of the listens whose release year is known (also without an age: progress)
}

// formativeAge: music from around this age stays with people longest (the "reminiscence bump").
const formativeAge = 18

// listenAge is the age, in the given year, of someone who was formativeAge when the average release year
// of the year's listens came out. The average, not the middle: with lots of new releases the middle year
// lands on last year and old favourites would not count at all. hist counts listens per release year; plays is all listens of the year.
// Age and mid are 0 when too few years are known to say anything; share is always filled in.
func listenAge(hist map[int]int, plays, year int) (age, mid, share int) {
	known, sum := 0, 0
	for y, n := range hist {
		if y >= 1900 && y <= year {
			known, sum = known+n, sum+y*n
		}
	}
	if plays > 0 {
		share = known * 100 / plays
	}
	if known < 20 || known*3 < plays { // shortcut: fixed thresholds (20 listens, a third known); tune when real data shows otherwise
		return 0, 0, share
	}
	mid = (sum + known/2) / known // rounded
	return year - mid + formativeAge, mid, share
}

// buildWrap computes the stats from the year's plays (oldest first); topTrack is the year's number one track.
func (s *Server) buildWrap(plays []store.Play, loc *time.Location, topTrack int64) wrapStats {
	w := wrapStats{Hours: make([]int, 24), Apps: []wrapApp{}, TopTrackMonth: -1}
	perDay := map[string]int{}
	type dayTrack struct {
		day   string
		track int64
	}
	repeats := map[dayTrack]int{}
	apps := map[string]*wrapApp{} // lower-case name -> app; the most used spelling wins
	spellings := map[string]map[string]int{}
	months := make([]int, 12)

	for _, p := range plays {
		t := time.Unix(p.TS, 0).In(loc)
		day := t.Format("2006-01-02")
		w.Hours[t.Hour()]++
		perDay[day]++
		repeats[dayTrack{day, p.TrackID}]++

		if p.TrackID == topTrack {
			months[t.Month()-1]++
		}
		if c := strings.TrimSpace(p.Client); c != "" && !isRelayName(c) { // a relay passes listens on, it is not an app
			k := strings.ToLower(c)
			if apps[k] == nil {
				apps[k], spellings[k] = &wrapApp{}, map[string]int{}
			}
			apps[k].Count++
			spellings[k][c]++
		}
	}
	for day, n := range perDay {
		if n > w.BusiestCount || (n == w.BusiestCount && day < w.BusiestDay) {
			w.BusiestDay, w.BusiestCount = day, n
		}
	}
	var best dayTrack
	for k, n := range repeats {
		if n > w.RepeatCount || (n == w.RepeatCount && (k.day < best.day || (k.day == best.day && k.track < best.track))) { // ties: the same pick every time
			best, w.RepeatCount = k, n
		}
	}
	if w.RepeatCount > 1 { // once is not a repeat
		w.RepeatDay = best.day
		for i := range plays {
			if plays[i].TrackID == best.track {
				w.Repeat = &plays[i]
				break
			}
		}
	} else {
		w.RepeatCount = 0
	}
	for k, a := range apps {
		top := 0
		for name, n := range spellings[k] {
			if n > top || (n == top && name < a.Name) {
				a.Name, top = name, n
			}
		}
		if a.Name == k { // only ever written in lower case ("spotify"): show it as a name
			r := []rune(a.Name)
			r[0] = unicode.ToUpper(r[0])
			a.Name = string(r)
		}
		w.Apps = append(w.Apps, *a)
	}
	sort.Slice(w.Apps, func(i, j int) bool {
		if w.Apps[i].Count != w.Apps[j].Count {
			return w.Apps[i].Count > w.Apps[j].Count
		}
		return w.Apps[i].Name < w.Apps[j].Name
	})
	if topTrack > 0 {
		for m, n := range months {
			if n > 0 && (w.TopTrackMonth < 0 || n > months[w.TopTrackMonth]) {
				w.TopTrackMonth = m
			}
		}
	}
	w.facts(plays, loc, topTrack)
	return w
}

func (s *Server) apiWrapped(w http.ResponseWriter, r *http.Request) {
	loc := s.loc()
	now := time.Now().In(loc)
	y := qInt(r, "y", now.Year())
	if s.St.FirstListenTS() == 0 || y < 1970 || y > now.Year() {
		jsonOK(w, wrapStats{Hours: make([]int, 24), Apps: []wrapApp{}, TopTrackMonth: -1})
		return
	}
	s.cachedJSON(w, "wrapped:"+strconv.Itoa(y), func() (any, error) {
		from := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
		f, t := from.Unix(), from.AddDate(1, 0, 0).Unix()
		plays, err := s.St.RangePlays(f, t, false, 1<<30)
		if err != nil {
			return nil, err
		}
		top, err := s.St.TopBetween("track", f, t, 1, 0)
		if err != nil {
			return nil, err
		}
		var topID int64
		if len(top) > 0 {
			topID = top[0].ID
		}
		hist, err := s.St.ReleaseYears(f, t)
		if err != nil {
			return nil, err
		}
		w := s.buildWrap(plays, loc, topID)
		artists, err := s.St.TopBetween("artist", f, t, 5, 0)
		if err != nil {
			return nil, err
		}
		w.artistCards(plays, artists, loc)
		if w.LoyalMonths >= 2 {
			w.LoyalImage = s.St.Image("artist", w.LoyalID)
		}
		w.Oldest, w.Newest, err = s.St.AlbumRange(f, t, y)
		if err != nil {
			return nil, err
		}
		w.ListenAge, w.AgeYear, w.AgeShare = listenAge(hist, len(plays), y)
		return w, nil
	})
}
