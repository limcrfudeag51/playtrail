package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"playtrail/internal/card"
	"playtrail/internal/store"
)

// A link to a public profile shows a card on social media: tags in the page, and a picture at sharePicture.
// With the login gate on there is neither, so nothing of a private history gets out.
const (
	sharePicture = "/share.jpg"
	shareLook    = "3"              // raise it when the picture looks different, so social media fetch it again
	shareCovers  = 40               // more would not be visible
	shareFresh   = time.Hour        // how long a drawn picture is used
	shareRest    = 10 * time.Second // between 2 drawings, whatever address they are asked for
	shareYear    = 365 * 24 * time.Hour
)

// previewBots read robots.txt before they show a card.
var previewBots = []string{"facebookexternalhit", "Twitterbot", "LinkedInBot", "Slackbot-LinkExpanding", "Discordbot", "TelegramBot", "WhatsApp"}

func previewBot(agent string) bool {
	return slices.ContainsFunc(previewBots, func(b string) bool { return strings.Contains(agent, b) })
}

type shareCard struct {
	mu    sync.Mutex
	key   string
	jpg   []byte
	drawn time.Time
}

type shareInfo struct {
	Line    string // how many plays, since when
	Artists []string
}

func (s *Server) robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if !s.Cfg.LoginGate {
		for _, b := range previewBots { // a group each, in case a bot does not read a shared one
			fmt.Fprintf(w, "User-agent: %s\nAllow: /\n\n", b)
		}
	}
	fmt.Fprint(w, "User-agent: *\nDisallow: /\n")
}

func (s *Server) shareInfo() (in shareInfo) {
	raw, err := s.cached("share", func() (any, error) {
		plays, first, err := s.St.Span()
		if err != nil {
			return nil, err
		}
		in := shareInfo{Line: spaced(plays) + " plays"}
		if plays == 1 {
			in.Line = "1 play"
		}
		if plays > 0 {
			in.Line += " since " + strconv.Itoa(time.Unix(first, 0).Year())
		}
		top, err := s.St.Top("artist", 0, 3, 0)
		for _, a := range top {
			in.Artists = append(in.Artists, a.Title)
		}
		return in, err
	})
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err != nil {
		s.Log.Warn("reading the share card failed", "err", err)
	}
	return in
}

// spaced writes 12345 as 12 345, which reads the same in every language.
func spaced(n int) string {
	out := strconv.Itoa(n)
	for i := len(out) - 3; i > 0; i -= 3 {
		out = out[:i] + "\u00a0" + out[i:]
	}
	return out
}

var ogTags = regexp.MustCompile(`(?m)^<meta property="og:[^\n]*\n`)

// sharePage puts the tags of the profile in the page.
func (s *Server) sharePage(r *http.Request, page []byte) []byte {
	in, name := s.shareInfo(), s.shareName()
	site := "http://" + r.Host
	if s.cookieSecure(r) {
		site = "https://" + r.Host
	}
	about := in.Line + "."
	if len(in.Artists) > 0 {
		about += " Most played: " + strings.Join(in.Artists, ", ") + "."
	}
	title := name + "’s music profile"
	sum := sha256.Sum256([]byte(shareLook + name + s.St.Setting("avatar", "") + time.Now().Format(time.DateOnly))) // a new address a day, as social media keep a picture for long
	var b strings.Builder
	tag := func(attr, k, v string) {
		fmt.Fprintf(&b, "<meta %s=\"%s\" content=\"%s\">\n", attr, k, html.EscapeString(v))
	}
	og := func(k, v string) { tag("property", "og:"+k, v) }
	og("type", "profile")
	og("site_name", "Playtrail")
	og("title", title)
	og("description", about)
	og("url", site+"/")
	og("image", site+sharePicture+"?v="+hex.EncodeToString(sum[:4]))
	og("image:type", "image/jpeg")
	og("image:width", strconv.Itoa(card.Width))
	og("image:height", strconv.Itoa(card.Height))
	og("image:alt", title)
	tag("name", "twitter:card", "summary_large_image")
	return bytes.Replace(ogTags.ReplaceAll(page, nil), []byte("</head>"), []byte(b.String()+"</head>"), 1)
}

func (s *Server) shareName() string { return s.username() }

// servePage sends the page, for a public profile with its own tags.
func (s *Server) servePage(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(s.Web, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !s.Cfg.LoginGate {
		page = s.sharePage(r, page)
	}
	sum := sha256.Sum256(page)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", `W/"`+hex.EncodeToString(sum[:8])+`"`)
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(page))
}

func (s *Server) serveShare(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.LoginGate {
		http.NotFound(w, r)
		return
	}
	jpg, err := s.shareJPEG(strings.ToLower(r.Host))
	if err != nil {
		s.Log.Error("drawing the share card failed", "err", err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeContent(w, r, "share.jpg", time.Time{}, bytes.NewReader(jpg))
}

// shareJPEG draws at most one picture at a time: a shared link makes many servers ask for it at once.
func (s *Server) shareJPEG(host string) ([]byte, error) {
	if len(host) > 100 {
		host = ""
	}
	s.share.mu.Lock()
	defer s.share.mu.Unlock()
	avatar, name := s.St.Setting("avatar", ""), s.shareName()
	key := fmt.Sprint(name, avatar, host, time.Now().Truncate(shareFresh).Unix())
	if s.share.key == key || time.Since(s.share.drawn) < shareRest {
		return s.share.jpg, nil
	}
	c := card.Card{Name: name, Line: s.shareInfo().Line, Site: host, Photo: s.picture(avatar)}
	for _, since := range []int64{time.Now().Add(-shareYear).Unix(), 0} { // the albums of this year, or of all time
		albums, err := s.St.Top("album", since, 2*shareCovers, 0)
		if err != nil {
			return nil, err
		}
		if c.Covers = s.covers(albums); len(c.Covers) >= shareCovers/2 {
			break
		}
	}
	jpg, err := c.JPEG()
	if err != nil {
		return nil, err
	}
	s.share.key, s.share.jpg, s.share.drawn = key, jpg, time.Now()
	return jpg, nil
}

func (s *Server) covers(albums []store.Item) (out []image.Image) {
	for _, a := range albums {
		if img := s.picture(a.Image); img != nil && len(out) < shareCovers {
			out = append(out, img)
		}
	}
	return out
}

// picture reads a stored picture, nil when there is none.
func (s *Server) picture(id string) image.Image {
	f, err := os.Open(imageFile(s.Cfg.DataDir, id, 300))
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
}
