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
	On      bool   `json:"on"`
	Amount  int    `json:"amount"`
	Columns int    `json:"columns"` // pictures next to each other on a wide screen
	Layout  string `json:"layout"`
	Period  string `json:"period"` // "home" follows the period chosen on Home
}

type homeTracks struct {
	On     bool `json:"on"`
	Amount int  `json:"amount"`
}

type homeGrids struct {
	Artist homeGrid   `json:"artist"`
	Album  homeGrid   `json:"album"`
	Track  homeTracks `json:"track"`
	More   string     `json:"more"`  // "Load more" under Recently played
	Order  []string   `json:"order"` // from top to bottom, under the numbers of the period
	Gap    bool       `json:"gap"`
	Names  bool       `json:"names"`
	Wide   bool       `json:"wide"`
}

var moreStyles = map[string]bool{"button": true, "link": true, "off": true}

var gridLayouts = map[string]bool{"even": true, "lead": true, "steps": true, "mix": true}

func (g homeGrid) valid() bool {
	_, period := periodDays[g.Period]
	return g.Amount >= 1 && g.Amount <= maxGridAmount && g.Columns >= 2 && g.Columns <= 10 && gridLayouts[g.Layout] && (period || g.Period == "home")
}

func (g homeGrids) valid() bool {
	order := slices.Sorted(slices.Values(g.Order))
	return g.Artist.valid() && g.Album.valid() && g.Track.Amount >= 1 && g.Track.Amount <= maxGridAmount && moreStyles[g.More] && slices.Equal(order, []string{"album", "artist", "recent", "track"})
}

func defaultGrids() homeGrids {
	one := homeGrid{Amount: 8, Columns: 4, Layout: "even", Period: "home"}
	return homeGrids{Artist: one, Album: one, Track: homeTracks{On: true, Amount: 5}, More: "button", Order: []string{"artist", "track", "album", "recent"}, Names: true}
}

func (s *Server) homeGrids() homeGrids {
	g := defaultGrids()
	if json.Unmarshal([]byte(s.St.Setting("home_grids", "{}")), &g) != nil || !g.valid() {
		return defaultGrids()
	}
	return g
}

func (s *Server) setHomeGrids(w http.ResponseWriter, r *http.Request) {
	g := s.homeGrids() // what is not sent stays as it is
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
	jsonOK(w, g)
}
