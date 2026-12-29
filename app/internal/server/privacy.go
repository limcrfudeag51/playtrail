package server

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"playtrail/internal/egress"
)

// Settings → Privacy: which services Playtrail may contact, what each gets to see and when it was last contacted.
// A Server is the gate (package egress) for the requests of its account, so what is off here is not contacted at all.
//
// The settings only exist while something is off. That way a restored backup can switch services off, never on.
const (
	offAll  = "out_off"   // nothing may go out
	offOne  = "out_off:"  // + service: this one may not
	lastOut = "out_last:" // + service: when it was last contacted
)

// lookups are the same for the whole server: what the main user switches off is off for everyone.
var lookups = []string{"musicbrainz", "caa", "deezer", "itunes", "spotify", "link", "github"}

// connections belong to one account, so for the other accounts only the big switch of the main user counts.
var connections = []string{"listenbrainz", "lastfm", "relay"}

// The user's own Navidrome and Jellyfin also have a switch (offOne + "navidrome"), but stay on when nothing may go
// out: they are not outside services, so they do not pass this gate. See navidromeOff and jellyfinOff.
var ownServers = []string{"navidrome", "jellyfin"}

// May reports whether this account's requests to a service may go out.
func (s *Server) May(service string) bool {
	return !s.setOff(service) && !s.off(service) && (s.Cfg.Barred == nil || !s.Cfg.Barred(service))
}

// Note remembers that a service is being contacted, to the minute.
func (s *Server) Note(service string) {
	now := time.Now().Unix()
	s.outMu.Lock()
	fresh := now-s.outAt[service] < 60
	if !fresh {
		s.outAt[service] = now
	}
	s.outMu.Unlock()
	if !fresh {
		_ = s.St.SetSetting(lastOut+service, strconv.FormatInt(now, 10))
	}
}

var _ egress.Gate = (*Server)(nil)

// setOff: switched off by the server's environment variables.
func (s *Server) setOff(service string) bool {
	if s.Cfg.Offline {
		return true
	}
	if service == "github" {
		return s.Cfg.DisableUpdates
	}
	on, listed := s.Cfg.ImageSrc[service]
	return listed && !on
}

// off: switched off in this account's own settings. When that cannot be read nothing goes out.
func (s *Server) off(service string) bool {
	var n int
	err := s.St.DB.QueryRow(`SELECT count(*) FROM settings WHERE k IN (?,?)`, offAll, offOne+service).Scan(&n)
	return err != nil || n > 0
}

// offForAll is what the main user's switches mean for the other accounts.
func (s *Server) offForAll(service string) bool {
	if slices.Contains(lookups, service) {
		return s.off(service)
	}
	return s.off("")
}

type outService struct {
	ID   string `json:"id"`
	On   bool   `json:"on"`             // this account's own switch
	By   string `json:"by,omitempty"`   // who else has it off: "server" (environment variables) or "main" (the main user)
	Last int64  `json:"last,omitempty"` // when it was last contacted; for the main user by anyone on this server
	Set  bool   `json:"set"`            // in use: a connection that is set up, or a lookup
}

func (s *Server) getPrivacy(w http.ResponseWriter, _ *http.Request) {
	out := []outService{}
	for _, id := range slices.Concat(lookups, connections) {
		set := true
		switch id {
		case "github": // only the main user's page asks
			set = s.hub == nil || s.isAdmin()
		case "spotify":
			set = s.Cfg.SpotifyID != "" && s.Cfg.SpotifySecret != ""
		case "relay":
			set = s.Cfg.RelayURL != ""
		case "listenbrainz":
			set = s.St.Setting(lbFollow.k("user"), "") != ""
		case "lastfm":
			set = s.St.Setting(fmFollow.k("user"), "") != ""
		}
		o := outService{ID: id, On: s.St.Setting(offOne+id, "") == "", Set: set}
		if s.setOff(id) {
			o.By = "server"
		} else if s.Cfg.Barred != nil && s.Cfg.Barred(id) {
			o.By = "main"
		}
		who := []*Server{s}
		if s.isAdmin() {
			who = s.everyone()
		}
		for _, x := range who {
			at, _ := strconv.ParseInt(x.St.Setting(lastOut+id, "0"), 10, 64)
			o.Last = max(o.Last, at)
		}
		out = append(out, o)
	}
	navidrome, _ := s.navidromeSet()
	by := ""
	if s.Cfg.Offline {
		by = "server"
	} else if s.Cfg.Barred != nil && s.Cfg.Barred("") {
		by = "main"
	}
	jsonOK(w, map[string]any{"offline": s.St.Setting(offAll, "") != "", "by": by, "services": out, "navidrome": navidrome, "navidromeOn": !s.navidromeOff(),
		"jellyfin": s.jellyfinSet().base, "jellyfinOn": !s.jellyfinOff(), "sso": s.oidcName()})
}

// setPrivacy switches one service on or off, or with an empty name everything at once.
func (s *Server) setPrivacy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Service string
		On      bool
	}
	if !decode(w, r, &in) {
		return
	}
	key := offAll
	if in.Service != "" {
		if !slices.Contains(lookups, in.Service) && !slices.Contains(connections, in.Service) && !slices.Contains(ownServers, in.Service) {
			jsonErr(w, 400, "Unknown service")
			return
		}
		key = offOne + in.Service
	}
	var err error
	if in.On {
		err = s.St.DeleteSetting(key)
	} else {
		err = s.St.SetSetting(key, "1")
	}
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	if in.On { // what was not found while it was off may be there
		who := []*Server{s}
		if s.isAdmin() {
			who = s.everyone()
		}
		for _, x := range who {
			if err := x.St.ForgetMisses(); err != nil {
				s.Log.Error("privacy", "err", err)
			}
			x.kickArt()
			for _, f := range followers { // what was played meanwhile comes in right away
				if in.Service == "" || in.Service == f.path && x == s {
					x.jobs.Go(func() { x.followOnce(x.Ctx(), f) })
				}
			}
			x.jobs.Go(func() { x.syncLoved(x.Ctx()) })
		}
	}
	s.getPrivacy(w, r)
}

// offMsg is what someone sees who asks for something that is switched off.
const offMsg = "This is switched off in Settings → Privacy"
