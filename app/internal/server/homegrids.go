package server

import (
	"encoding/json"
	"net/http"
	"slices"
)

// The picture grids on Home: top artists and top albums. Kept on the server and not in the browser, so your
// other devices and whoever looks at a public page see the Home you made.

const maxGridAmount = 200 // what /top gives at most

type homeGrid struct {
	On       bool   `json:"on"`
	Amount   int    `json:"amount"`
	Columns  int    `json:"columns"` // pictures next to each other on a wide screen
	Layout   string `json:"layout"`
	Period   string `json:"period"`   // "home" follows the period chosen on Home
	Fallback string `json:"fallback"` // the period to show when Period has too few to fill Amount; "" is off
}

type homeTracks struct {
	On       bool   `json:"on"`
	Amount   int    `json:"amount"`
	Period   string `json:"period"`
	Fallback string `json:"fallback"`
}

type homeGrids struct {
	Artist homeGrid   `json:"artist"`
	Album  homeGrid   `json:"album"`
	Track  homeTracks `json:"track"`
	More   string     `json:"more"`  // "Load more" under Recently played
	Order  []string   `json:"order"` // from top to bottom, under the numbers of the period
	Side   []string   `json:"side"`  // these stand to the right of the one before them; nil: nobody chose, see beside()
	Gap    bool       `json:"gap"`
	Names  bool       `json:"names"`
	Wide   bool       `json:"wide"`
}

var moreStyles = map[string]bool{"button": true, "link": true, "off": true}

var gridLayouts = map[string]bool{"even": true, "lead": true, "steps": true, "mix": true}

func validPeriods(period, fallback string) bool {
	_, one := periodDays[period]
	_, two := periodDays[fallback]
	return (one || period == "home") && (two || fallback == "")
}

func (g homeGrid) valid() bool {
	return g.Amount >= 1 && g.Amount <= maxGridAmount && g.Columns >= 2 && g.Columns <= 10 && gridLayouts[g.Layout] && validPeriods(g.Period, g.Fallback)
}

func (g homeGrids) valid() bool {
	order := slices.Sorted(slices.Values(g.Order))
	for i, side := 0, false; i < len(g.Order); i++ { // never three in a row
		was := side
		side = slices.Contains(g.Side, g.Order[i])
		if side && (i == 0 || was) {
			return false
		}
	}
	for i, kind := range g.Side {
		if !slices.Contains(g.Order, kind) || slices.Contains(g.Side[:i], kind) {
			return false
		}
	}
	return g.Artist.valid() && g.Album.valid() && g.Track.Amount >= 1 && g.Track.Amount <= maxGridAmount && validPeriods(g.Track.Period, g.Track.Fallback) && moreStyles[g.More] && slices.Equal(order, []string{"album", "artist", "recent", "track"})
}

func defaultGrids() homeGrids {
	one := homeGrid{Amount: 8, Columns: 4, Layout: "even", Period: "home"}
	return homeGrids{Artist: one, Album: one, Track: homeTracks{On: true, Amount: 5, Period: "home"}, More: "button", Order: []string{"artist", "track", "album", "recent"}, Names: true}
}

// beside says what stands next to what until someone chooses: the artists and the tracks, when both are lists.
func (g homeGrids) beside() []string {
	a, t := slices.Index(g.Order, "artist"), slices.Index(g.Order, "track")
	if g.Artist.On || max(a, t)-min(a, t) != 1 {
		return []string{}
	}
	return []string{g.Order[max(a, t)]}
}

// homeGrids is what Home shows.
func (s *Server) homeGrids() homeGrids {
	g := s.savedGrids()
	if g.Side == nil {
		g.Side = g.beside()
	}
	return g
}

func (s *Server) savedGrids() homeGrids {
	g := defaultGrids()
	if json.Unmarshal([]byte(s.St.Setting("home_grids", "{}")), &g) != nil || !g.valid() {
		return defaultGrids()
	}
	return g
}

func (s *Server) setHomeGrids(w http.ResponseWriter, r *http.Request) {
	s.gridsMu.Lock() // two changes at once must not undo each other
	defer s.gridsMu.Unlock()
	g := s.savedGrids() // what is not sent stays as it is
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&g) != nil || !g.valid() {
		jsonErr(w, 400, "Invalid request")
		return
	}
	b, err := json.Marshal(g)
	if err == nil {
		err = s.St.SetSetting("home_grids", string(b))
	}
	if err != nil {
		s.Log.Error("home grids", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, s.homeGrids())
}

// clearHomeGrids puts Home back to how it is on a new server.
func (s *Server) clearHomeGrids(w http.ResponseWriter, r *http.Request) {
	s.gridsMu.Lock()
	defer s.gridsMu.Unlock()
	if err := s.St.SetSetting("home_grids", "{}"); err != nil {
		s.Log.Error("home grids", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, s.homeGrids())
}
