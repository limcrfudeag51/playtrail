package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
)

// releasesURL is the newest Playtrail release on GitHub. The browser cannot ask it itself (the page may only talk to its own server).
var releasesURL = "https://api.github.com/repos/limcrfudeag51/playtrail/releases/latest"

var latestRel struct {
	sync.Mutex
	at             time.Time
	tag, url, body string
	done           chan struct{}
}

// handleUpdate says whether a newer release than this build is out. GitHub is asked at most every 6 hours,
// or right away with ?now (the "Check now" button), but still not more than once a minute.
func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.May("github") {
		jsonErr(w, 404, "Update checks are disabled")
		return
	}
	tag, link, notes, err := s.latestRelease(r, r.URL.Query().Has("now"))
	if err != nil {
		s.Log.Warn("update check", "err", err)
		jsonErr(w, 502, "Could not reach GitHub")
		return
	}
	jsonOK(w, map[string]any{"current": Version, "latest": tag, "url": link, "notes": notes, "newer": newer(tag, Version)})
}

func (s *Server) latestRelease(r *http.Request, now bool) (string, string, string, error) {
	var ch chan struct{}
	for {
		latestRel.Lock()
		if age := time.Since(latestRel.at); latestRel.tag != "" && (age < time.Minute || !now && age < 6*time.Hour) {
			tag, link, body := latestRel.tag, latestRel.url, latestRel.body
			latestRel.Unlock()
			return tag, link, body, nil
		}
		if latestRel.done != nil {
			wait := latestRel.done
			latestRel.Unlock()
			select {
			case <-wait:
				continue
			case <-r.Context().Done():
				return "", "", "", r.Context().Err()
			}
		}
		ch = make(chan struct{})
		latestRel.done = ch
		latestRel.Unlock()
		break
	}
	var fetchedTag, fetchedURL, fetchedBody string
	defer func() {
		latestRel.Lock()
		if fetchedTag != "" {
			latestRel.at, latestRel.tag, latestRel.url, latestRel.body = time.Now(), fetchedTag, fetchedURL, fetchedBody
		}
		latestRel.done = nil
		close(ch)
		latestRel.Unlock()
	}()
	req, err := http.NewRequestWithContext(egress.To(r.Context(), "github"), "GET", releasesURL, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", "", "", fmt.Errorf("github: %s", res.Status)
	}
	var rel struct {
		Tag  string `json:"tag_name"`
		URL  string `json:"html_url"`
		Body string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&rel); err != nil {
		return "", "", "", err
	}
	if !strings.HasPrefix(rel.URL, "https://github.com/limcrfudeag51/playtrail/") {
		rel.URL = "https://github.com/limcrfudeag51/playtrail/releases" // only ever link to this repository on GitHub
	}
	body := strings.TrimSpace(rel.Body)
	if runes := []rune(body); len(runes) > 4000 {
		body = string(runes[:4000])
	}
	fetchedTag, fetchedURL, fetchedBody = rel.Tag, rel.URL, body
	return rel.Tag, rel.URL, body, nil
}

// newer reports whether tag (v1.2.3) is a later version than cur. A build without a version tag ("dev") never asks to update.
func newer(tag, cur string) bool {
	a, okA := semver(tag)
	b, okB := semver(cur)
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return !strings.Contains(tag, "-") && strings.Contains(cur, "-") // v0.6.0 is newer than v0.6.0-beta.1
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if !strings.HasPrefix(v, "v") || len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		p, _, _ = strings.Cut(p, "-") // v1.2.3-rc1 counts as v1.2.3
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
