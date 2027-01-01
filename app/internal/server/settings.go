package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
)

// settingsParts is everything the settings page shows, each with an address of its own.
var settingsParts = []string{"me", "privacy", "2fa", "oidc", "sessions", "tokens", "importers", "navidrome", "images", "apps", "follow/listenbrainz", "follow/lastfm", "merges", "users", "jellyfin"}

// answer keeps what a handler sends, instead of sending it.
type answer struct {
	head   http.Header
	status int
	body   bytes.Buffer
}

func (a *answer) Header() http.Header { return a.head }
func (a *answer) WriteHeader(code int) {
	if a.status == 0 {
		a.status = code
	}
}
func (a *answer) Write(b []byte) (int, error) {
	a.WriteHeader(http.StatusOK)
	return a.body.Write(b)
}

// allSettings answers all of settingsParts at once: on a phone fourteen requests are four trips to the server and back.
// Every part still goes through its own route, with the same login and admin checks. One that fails has a status of its own.
func (s *Server) allSettings(mux http.Handler) http.HandlerFunc {
	type part struct {
		Status int             `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		answers := make([]answer, len(settingsParts))
		var wg sync.WaitGroup
		for i, name := range settingsParts {
			req := r.Clone(r.Context())
			req.URL = &url.URL{Path: "/api/v1/" + name}
			req.RequestURI = req.URL.Path
			answers[i].head = http.Header{}
			wg.Go(func() {
				defer func() {
					if err := recover(); err != nil { // a goroutine of our own: net/http does not catch it
						s.Log.Error("settings", "part", name, "err", err)
						answers[i].status = http.StatusInternalServerError
					}
				}()
				mux.ServeHTTP(&answers[i], req)
			})
		}
		wg.Wait()
		out := make(map[string]part, len(settingsParts))
		for i, name := range settingsParts {
			p := part{answers[i].status, bytes.TrimSpace(answers[i].body.Bytes())}
			if !json.Valid(p.Data) {
				p.Data = json.RawMessage("{}")
			}
			out[name] = p
		}
		jsonOK(w, out)
	}
}
