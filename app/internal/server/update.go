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
)

// releasesURL is the newest Playtrail release on GitHub. The browser cannot ask it itself (the page may only talk to its own server).
var releasesURL = "https://api.github.com/repos/limcrfudeag51/playtrail/releases/latest"

var latestRel struct {
	sync.Mutex
	at       time.Time
	tag, url string
}

// handleUpdate says whether a newer release than this build is out. GitHub is asked at most every 6 hours,
// or right away with ?now (the "Check now" button), but still not more than once a minute.
func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	tag, link, err := s.latestRelease(r, r.URL.Query().Has("now"))
	if err != nil {
		s.Log.Warn("update check", "err", err)
		jsonErr(w, 502, "Could not reach GitHub")
		return
	}
	jsonOK(w, map[string]any{"current": Version, "latest": tag, "url": link, "newer": newer(tag, Version)})
}

func (s *Server) latestRelease(r *http.Request, now bool) (string, string, error) {
	latestRel.Lock()
	defer latestRel.Unlock()
	if age := time.Since(latestRel.at); latestRel.tag != "" && (age < time.Minute || !now && age < 6*time.Hour) {
		return latestRel.tag, latestRel.url, nil
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", releasesURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", "", fmt.Errorf("github: %s", res.Status)
	}
	var rel struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&rel); err != nil {
		return "", "", err
	}
	if !strings.HasPrefix(rel.URL, "https://github.com/") {
		rel.URL = "https://github.com/limcrfudeag51/playtrail/releases" // only ever link to GitHub
	}
	latestRel.at, latestRel.tag, latestRel.url = time.Now(), rel.Tag, rel.URL
	return rel.Tag, rel.URL, nil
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
	return false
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
