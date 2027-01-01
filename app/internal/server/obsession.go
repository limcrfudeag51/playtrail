package server

import (
	"encoding/json"
	"net/http"
	"time"

	"playtrail/internal/store"
)

// The current obsession on top of Home: the song you play most these days, or one you picked yourself.

const (
	obsessionKey  = "obsession"
	obsessionDays = 14 // long enough that one evening does not change it
	obsessionMin  = 3  // plays; fewer is no obsession
	maxKeepDays   = 365
)

type obsession struct {
	Off   bool  `json:"off,omitempty"`
	Track int64 `json:"track,omitempty"` // picked by hand; 0: from your listening
	Days  int   `json:"days,omitempty"`  // how long the picked song stays; 0: until you change it
	Until int64 `json:"until,omitempty"`
}

type obsessionView struct {
	On     bool        `json:"on"`
	Picked bool        `json:"picked"`
	Days   int         `json:"days"`
	Until  int64       `json:"until,omitempty"`
	Window int         `json:"window"`
	Item   *store.Item `json:"item"`
}

func (s *Server) routesObsession(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/obsession", s.readable(func(w http.ResponseWriter, _ *http.Request) { s.sendObsession(w) }))
	mux.HandleFunc("POST /api/v1/obsession", s.requireLogin(s.setObsession, true))
}

func (s *Server) obsession() (o obsession) {
	_ = json.Unmarshal([]byte(s.St.Setting(obsessionKey, "{}")), &o) // unreadable: as if nothing was set
	if o.Until != 0 && o.Until <= time.Now().Unix() {
		o.Track, o.Days, o.Until = 0, 0, 0
	}
	return o
}

func (s *Server) sendObsession(w http.ResponseWriter) {
	o := s.obsession()
	v := obsessionView{On: !o.Off, Window: obsessionDays}
	var err error
	if v.On && o.Track != 0 {
		v.Item, err = first(s.St.TrackTotals(o.Track))
		if v.Item != nil {
			v.Picked, v.Days, v.Until = true, o.Days, o.Until
		}
	}
	if v.On && v.Item == nil && err == nil { // also when the picked song was deleted
		today := s.startOfDay(time.Now()) // full days only: the song changes at midnight, not with every play
		v.Item, err = first(s.St.TopBetween("track", today.AddDate(0, 0, -obsessionDays).Unix(), today.Unix(), 1, 0))
		if v.Item != nil && v.Item.Count < obsessionMin {
			v.Item = nil
		}
	}
	if err != nil {
		s.Log.Error("obsession", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, v)
}

func first(items []store.Item, err error) (*store.Item, error) {
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

func (s *Server) setObsession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On    *bool  `json:"on"`
		Track *int64 `json:"track"`
		Days  int    `json:"days"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in) != nil || in.Days < 0 || in.Days > maxKeepDays {
		jsonErr(w, 400, "Invalid request")
		return
	}
	o := s.obsession()
	if in.On != nil {
		o.Off = !*in.On
	}
	if in.Track != nil {
		o.Track, o.Days, o.Until = *in.Track, 0, 0
		if o.Track != 0 {
			if items, err := s.St.TrackTotals(o.Track); err != nil || len(items) == 0 {
				jsonErr(w, 404, "Not found")
				return
			}
			if o.Days = in.Days; o.Days > 0 {
				o.Until = time.Now().AddDate(0, 0, o.Days).Unix()
			}
		}
	}
	b, err := json.Marshal(o)
	if err == nil {
		err = s.St.SetSetting(obsessionKey, string(b))
	}
	if err != nil {
		s.Log.Error("obsession", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	s.sendObsession(w)
}
