package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v0.4.2", "v0.4.1", true},
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.0", true},
		{"v0.4.1", "v0.4.1", false},
		{"v0.4.0", "v0.4.1", false},
		{"v0.4.2", "dev", false},
		{"nonsense", "v0.4.1", false},
		{"v0.5.0-rc1", "v0.4.1", true},
		{"v0.6.0", "v0.6.0-beta.1", true},
		{"v0.5.1", "v0.6.0-beta.1", false},
		{"v0.6.0-beta.1", "v0.6.0-beta.1", false},
	}
	for _, c := range cases {
		if got := newer(c.tag, c.cur); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.tag, c.cur, got, c.want)
		}
	}
}

func TestLatestReleaseNow(t *testing.T) {
	var hits atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(25 * time.Millisecond)
		w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/other/repo","body":"## New\n- Faster charts"}`))
	}))
	defer gh.Close()
	old := releasesURL
	releasesURL = gh.URL
	defer func() { releasesURL = old }()
	s := &Server{HTTP: gh.Client()}
	req := httptest.NewRequest("GET", "/api/v1/update", nil)
	set := func(tag string, age time.Duration) {
		latestRel.Lock()
		latestRel.tag, latestRel.url, latestRel.body, latestRel.at = tag, "https://github.com/limcrfudeag51/playtrail/releases", "cached notes", time.Now().Add(-age)
		latestRel.Unlock()
	}
	check := func(now bool, wantTag, wantURL, wantNotes string) {
		t.Helper()
		tag, link, notes, err := s.latestRelease(req, now)
		if err != nil || tag != wantTag || link != wantURL || notes != wantNotes {
			t.Fatalf("now=%v: got (%q, %q, %q, %v); want (%q, %q, %q)", now, tag, link, notes, err, wantTag, wantURL, wantNotes)
		}
	}
	set("v1.0.0", 2*time.Minute)
	check(false, "v1.0.0", "https://github.com/limcrfudeag51/playtrail/releases", "cached notes") // within 6 hours: the saved answer
	// Concurrent ?now requests coalesce into one upstream call and rewrite non-Playtrail URLs.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			check(true, "v9.9.9", "https://github.com/limcrfudeag51/playtrail/releases", "## New\n- Faster charts")
		})
	}
	wg.Wait()
	if n := hits.Load(); n != 1 {
		t.Fatalf("concurrent fetches hit GitHub %d times, want 1", n)
	}
	set("v1.0.0", 10*time.Second)
	check(true, "v1.0.0", "https://github.com/limcrfudeag51/playtrail/releases", "cached notes") // but not more than once a minute
}
