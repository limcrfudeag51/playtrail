package server

import (
	"net/http"
	"net/http/httptest"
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
	}
	for _, c := range cases {
		if got := newer(c.tag, c.cur); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.tag, c.cur, got, c.want)
		}
	}
}

func TestLatestReleaseNow(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/x"}`))
	}))
	defer gh.Close()
	old := releasesURL
	releasesURL = gh.URL
	defer func() { releasesURL = old }()
	s := &Server{HTTP: gh.Client()}
	req := httptest.NewRequest("GET", "/api/v1/update", nil)
	set := func(tag string, age time.Duration) {
		latestRel.Lock()
		latestRel.tag, latestRel.url, latestRel.at = tag, "https://github.com/x", time.Now().Add(-age)
		latestRel.Unlock()
	}
	check := func(now bool, want string) {
		t.Helper()
		if tag, _, err := s.latestRelease(req, now); err != nil || tag != want {
			t.Fatalf("now=%v: got %q, %v; want %q", now, tag, err, want)
		}
	}
	set("v1.0.0", 2*time.Minute)
	check(false, "v1.0.0") // within 6 hours: the saved answer
	check(true, "v9.9.9")  // "check now" asks GitHub again
	set("v1.0.0", 10*time.Second)
	check(true, "v1.0.0") // but not more than once a minute
}
