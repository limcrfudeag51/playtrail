package server

import (
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Settings → Account → Logged-in devices. A device is known by its browser and system only: no address, no full user
// agent, because that is all it takes to recognise your own.

// seenEvery is how exact "last used" is; more often would mean a write for every request.
const seenEvery = 5 * time.Minute

var systems = []struct{ in, name string }{
	{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "ChromeOS"}, {"Windows", "Windows"},
	{"Macintosh", "Mac"}, {"Darwin", "iPhone"}, {"Linux", "Linux"},
}

var browsers = []struct{ in, name string }{ // most call themselves Chrome and Safari as well, so those come last
	{"Edg", "Edge"}, {"OPR/", "Opera"}, {"OPT/", "Opera"}, {"SamsungBrowser", "Samsung Internet"}, {"Vivaldi", "Vivaldi"},
	{"Firefox", "Firefox"}, {"FxiOS", "Firefox"}, {"; wv)", "Playtrail app"}, {"Dalvik", "Playtrail app"}, {"CFNetwork", "Playtrail app"},
	{"CriOS", "Chrome"}, {"Chrome", "Chrome"}, {"Safari", "Safari"},
}

var product = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 ._-]{0,29}`)

// deviceName turns a user agent into "Safari|iPhone"; either half can be empty.
func deviceName(ua string) string {
	first := func(list []struct{ in, name string }) string {
		for _, x := range list {
			if strings.Contains(ua, x.in) {
				return x.name
			}
		}
		return ""
	}
	browser := first(browsers)
	if browser == "" { // a script or another app: the name it starts with, such as curl
		browser = strings.TrimSpace(product.FindString(ua))
	}
	return browser + "|" + first(systems)
}

// touchSession notes that a session is in use.
func (s *Server) touchSession(id, ua string, seen int64) {
	now := time.Now()
	if now.Sub(time.Unix(seen, 0)) < seenEvery {
		return
	}
	s.jobs.Go(func() { // not while the page waits: a restore can keep the database busy
		_, _ = s.St.DB.Exec(`UPDATE sessions SET seen=?, device=CASE device WHEN '' THEN ? ELSE device END WHERE id=?`, now.Unix(), deviceName(ua), id)
	})
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.DB.Query(`SELECT rowid,id,created,seen,device FROM sessions WHERE expires>? ORDER BY id=? DESC, seen DESC, rowid DESC`, time.Now().Unix(), sessionID(r)) // this device first
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	defer rows.Close()
	type session struct {
		ID      int64  `json:"id"`
		Created int64  `json:"created"` // 0: logged in before Playtrail kept this
		Seen    int64  `json:"seen"`
		Browser string `json:"browser"`
		System  string `json:"system"`
		This    bool   `json:"this"`
	}
	out := []session{}
	mine := sessionID(r)
	for rows.Next() {
		var x session
		var id, device string
		if err := rows.Scan(&x.ID, &id, &x.Created, &x.Seen, &device); err != nil {
			jsonErr(w, 500, "Something went wrong")
			return
		}
		x.Browser, x.System, _ = strings.Cut(device, "|")
		x.This = id == mine
		out = append(out, x)
	}
	jsonOK(w, out)
}

// mayEndSessions asks for the password: whoever finds a device that is logged in must not be able to lock its owner out of the others.
func (s *Server) mayEndSessions(w http.ResponseWriter, r *http.Request) bool {
	var in struct{ Password string }
	if !decode(w, r, &in) || !s.knowsPassword(w, r, in.Password) {
		return false
	}
	s.loginLimit.undo(s.clientIP(r))
	return true
}

// endSession logs one device out, endOtherSessions every device but this one.
func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	if !s.mayEndSessions(w, r) {
		return
	}
	if _, err := s.St.DB.Exec(`DELETE FROM sessions WHERE rowid=?`, pathID(r)); err != nil {
		jsonErr(w, 500, "Logging out failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) endOtherSessions(w http.ResponseWriter, r *http.Request) {
	if !s.mayEndSessions(w, r) {
		return
	}
	if _, err := s.St.DB.Exec(`DELETE FROM sessions WHERE id<>?`, sessionID(r)); err != nil {
		jsonErr(w, 500, "Logging out failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// sessionID is how the session of a request is stored, "" without one.
func sessionID(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	return hashToken(c.Value)
}
