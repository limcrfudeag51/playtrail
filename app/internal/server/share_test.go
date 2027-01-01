package server

import (
	"image/jpeg"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"playtrail/internal/card"
)

func TestShareCard(t *testing.T) {
	e, _, _ := curateEnv(t) // Gorillaz
	page := "<head>\n<meta property=\"og:type\" content=\"website\">\n<meta property=\"og:title\" content=\"Playtrail\">\n</head>"
	e.srv.Web = fstest.MapFS{"index.html": {Data: []byte(page)}}
	e.srv.Cfg.Username = `Jo "x"`
	get := func(path string) (int, string) {
		rr := e.do("GET", path, nil, nil)
		return rr.Code, rr.Body.String()
	}
	e.srv.Cfg.LoginGate = true
	e.jar = nil
	if _, body := get("/"); body != page {
		t.Errorf("a private profile must keep the plain page: %s", body)
	}
	if code, _ := get("/share.jpg"); code != 404 {
		t.Errorf("a private profile has a picture: %d", code)
	}
	if _, body := get("/robots.txt"); body != "User-agent: *\nDisallow: /\n" {
		t.Errorf("robots of a private profile: %s", body)
	}
	e.srv.Cfg.LoginGate = false
	_, body := get("/artists")
	for _, want := range []string{`property="og:title" content="Jo &#34;x&#34;’s music profile"`, `content="http://example.com/share.jpg?v=`, "1 play since 1970. Most played: Gorillaz, De La Soul.", `name="twitter:card" content="summary_large_image"`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
	if strings.Count(body, "og:title") != 1 {
		t.Errorf("the old tags are still there: %s", body)
	}
	rr := e.do("GET", "/share.jpg", nil, nil)
	if img, err := jpeg.Decode(rr.Body); err != nil || img.Bounds().Dx() != card.Width || rr.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("picture: %d %v", rr.Code, err)
	}
	drawn := e.srv.share.drawn
	if _, err := e.srv.shareJPEG("other.example"); err != nil || e.srv.share.drawn != drawn {
		t.Errorf("another address draws the picture again at once: %v", err)
	}
	if _, body := get("/robots.txt"); !strings.HasPrefix(body, "User-agent: facebookexternalhit\nAllow: /\n\nUser-agent: Twitterbot\nAllow: /\n\n") || !strings.HasSuffix(body, "User-agent: *\nDisallow: /\n") {
		t.Errorf("robots: %s", body)
	}
}

// Only the preview bots of a public profile get past noindex.
func TestPreviewBotsHeader(t *testing.T) {
	e, _, _ := curateEnv(t)
	bot, search := "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)", "Mozilla/5.0 (compatible; Googlebot/2.1)"
	for _, c := range []struct {
		agent string
		gate  bool
		want  string
	}{{bot, false, ""}, {search, false, "noindex, nofollow"}, {bot, true, "noindex, nofollow"}} {
		e.srv.Cfg.LoginGate = c.gate
		for _, path := range []string{"/", "/share.jpg"} {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("User-Agent", c.agent)
			rr := httptest.NewRecorder()
			e.srv.Handler().ServeHTTP(rr, r)
			if got := rr.Header().Get("X-Robots-Tag"); got != c.want {
				t.Errorf("%s for %s, gate %v: %q", path, c.agent, c.gate, got)
			}
		}
	}
}

func TestSpaced(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1 000", 1234567: "1 234 567"} {
		if got := strings.ReplaceAll(spaced(n), "\u00a0", " "); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
}
