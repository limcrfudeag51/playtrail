// Package players finds out which app (Arpeggi, Sonora, ...) plays a track on a Subsonic server.
// Navidrome passes listens on under its own name; its now-playing list still knows the app.
package players

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"playtrail/internal/subsonic"
	"playtrail/internal/textnorm"
)

// A listen arrives while the track plays or shortly after, so a sighting is kept for a while.
const remember = 6 * time.Hour

type sighting struct {
	player, artist, lead string
	at                   time.Time
}

// Play is a track that has played long enough on the server to count as a listen.
type Play struct {
	Artist, Title, Album, Player string
	Artists                      []string // the artists apart, when the server lists them
	Start                        time.Time
	Duration                     int    // seconds, 0 if unknown
	CoverArt                     string // Navidrome's cover id for the album
}

type active struct {
	start, last time.Time
	played      time.Duration // only time spent playing counts, not time spent paused
	done        bool
	e           entry
}

type Resolver struct {
	OnPlay   func(Play) // called once per play, when it has lasted long enough
	act      map[string]*active
	conf     func() (url, params string) // read on every use, so changes in the settings page apply at once
	hc       *http.Client
	now      func() time.Time
	mu       sync.Mutex
	lastPoll time.Time
	seen     map[string][]sighting // normalised title -> recent sightings (one per artist spelling)
	state    map[string][]sighting // normalised title -> last reported state (player field holds "paused"/"playing")
}

// SetHTTPClient sets the HTTP client used to poll the Subsonic server.
func (r *Resolver) SetHTTPClient(hc *http.Client) {
	if r != nil && hc != nil {
		r.hc = hc
	}
}

type entry struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"` // OpenSubsonic
	Album      string `json:"album"`
	Duration   int    `json:"duration"`
	Username   string `json:"username"`
	MinutesAgo *int   `json:"minutesAgo"` // nil when the server does not say; resets to 0 when a track starts again
	State      string `json:"state"`      // "playing" / "paused" when the server reports it (OpenSubsonic playback report)
	PlayerName string `json:"playerName"`
	CoverArt   string `json:"coverArt"`
}

// New builds a resolver; conf returns the server address and query parameters ("" while not configured).
func New(conf func() (string, string)) *Resolver {
	return &Resolver{conf: conf, hc: &http.Client{Timeout: 3 * time.Second}, now: time.Now, seen: map[string][]sighting{}, act: map[string]*active{}, state: map[string][]sighting{}}
}

// ErrLogin: the server answers, but refuses the key or password.
var ErrLogin = errors.New("players: login refused")

var errNotConfigured = errors.New("players: no Subsonic server configured")

// Player returns the app that played (or plays) the track, or "".
func (r *Resolver) Player(ctx context.Context, artist, title string) string {
	if r == nil || title == "" {
		return ""
	}
	r.mu.Lock()
	stale := r.lastPoll.IsZero() || r.now().Sub(r.lastPoll) > 5*time.Second
	r.mu.Unlock()
	if stale {
		_ = r.refresh(ctx) // on failure the remembered list still helps
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.seen[norm(title)] {
		if r.now().Sub(s.at) <= remember && matches(s, artist) {
			return s.player
		}
	}
	return ""
}

// lead is the normalised first artist of "A feat. B" / "A, B" / "A & B".
func lead(artist string) string { return norm(textnorm.LeadArtist(artist)) }

// matches reports whether a sighting belongs to this artist spelling.
func matches(s sighting, artist string) bool {
	na := norm(artist)
	return (s.artist != "" && s.artist == na) || (s.lead != "" && s.lead == lead(artist))
}

func (r *Resolver) refresh(ctx context.Context) error {
	_, err := r.poll(ctx)
	return err
}

// poll reads the now-playing list and remembers who plays what; it returns how many tracks play.
func (r *Resolver) poll(ctx context.Context) (int, error) {
	url, params := r.conf()
	if url == "" || params == "" {
		return 0, errNotConfigured
	}
	req, err := subsonic.NewRequest(ctx, strings.TrimRight(url, "/")+"/rest/getNowPlaying", params+"&f=json&v=1.13.0&c=playtrail")
	if err != nil {
		return 0, err
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return 0, errors.New("players: getNowPlaying failed") // the error itself holds the address with the login
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("players: getNowPlaying returned %d", resp.StatusCode)
	}
	var out struct {
		R struct {
			Status string `json:"status"`
			NP     struct {
				Entry []entry `json:"entry"`
			} `json:"nowPlaying"`
		} `json:"subsonic-response"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return 0, fmt.Errorf("players: decode: %w", err)
	}
	if out.R.Status == "failed" {
		return 0, ErrLogin
	}
	r.mu.Lock()
	t := r.now()
	r.lastPoll = t
	user := userOf(params)
	r.state = map[string][]sighting{}
	for _, e := range out.R.NP.Entry {
		if !mine(e, user) {
			continue // another user on the same server: not our listening, not our pause
		}
		k := norm(e.Title)
		r.state[k] = append(r.state[k], sighting{player: strings.ToLower(e.State), artist: norm(e.Artist), lead: lead(e.Artist), at: t})
		if e.PlayerName != "" {
			r.seen[k] = append(keepRecent(r.seen[k], t, norm(e.Artist)), sighting{player: e.PlayerName, artist: norm(e.Artist), lead: lead(e.Artist), at: t})
		}
	}
	for k, list := range r.seen {
		if list = keepRecent(list, t, ""); len(list) == 0 {
			delete(r.seen, k)
		} else {
			r.seen[k] = list
		}
	}
	plays := r.observe(out.R.NP.Entry, params, t)
	r.mu.Unlock()
	if r.OnPlay != nil {
		for _, p := range plays {
			r.OnPlay(p) // outside mutex: callback writes to the database
		}
	}
	return len(out.R.NP.Entry), nil
}

// Check reads the now-playing list right now and returns how many of the user's own tracks are in it.
func (r *Resolver) Check(ctx context.Context) (int, error) {
	if _, err := r.poll(ctx); err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.act), nil
}

// Watching reports whether the now-playing list was read in the last two minutes, so plays are counted from it.
func (r *Resolver) Watching() bool {
	if r == nil {
		return false
	}
	if url, _ := r.conf(); url == "" { // disconnected or switched off a moment ago: scrobbles count by themselves again
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.lastPoll.IsZero() && r.now().Sub(r.lastPoll) < 2*time.Minute
}

// Saw reports whether this track showed up in the now-playing list at or after since. Only then did Playtrail
// judge the play itself; a track it never saw (polls failing, NAS hiccup) must still count from the scrobble.
func (r *Resolver) Saw(artist, title string, since time.Time) bool {
	if r == nil || title == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.seen[norm(title)] {
		if !s.at.Before(since) && matches(s, artist) {
			return true
		}
	}
	return false
}

// Paused reports whether the server's latest now-playing list shows this track as paused.
func (r *Resolver) Paused(artist, title string) bool {
	if r == nil || title == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	found := false
	for _, s := range r.state[norm(title)] {
		if r.now().Sub(s.at) < time.Minute && matches(s, artist) {
			if s.player != "paused" {
				return false // playing somewhere else wins
			}
			found = true
		}
	}
	return found
}

// keepRecent drops sightings that are too old, or (when artist is set) the earlier sighting of that same artist.
func keepRecent(list []sighting, t time.Time, artist string) []sighting {
	var out []sighting
	for _, s := range list {
		if t.Sub(s.at) <= remember && (artist == "" || s.artist != artist) {
			out = append(out, s)
		}
	}
	return out
}

func userOf(params string) string {
	if q, err := url.ParseQuery(params); err == nil {
		return q.Get("u")
	}
	return ""
}

func mine(e entry, user string) bool {
	return e.Title != "" && (user == "" || e.Username == "" || strings.EqualFold(e.Username, user))
}

// threshold: half the track, at most four minutes, at least 30 seconds (90 when the length is unknown).
func threshold(duration int) time.Duration {
	if duration <= 0 {
		return 90 * time.Second
	}
	d := time.Duration(duration) * time.Second / 2
	return min(max(d, 30*time.Second), 4*time.Minute)
}

// observe follows the now-playing list (caller holds the lock) and returns the plays that just reached their threshold.
// Time spent paused is not counted (only when the server reports a state).
func (r *Resolver) observe(entries []entry, params string, t time.Time) []Play {
	user := userOf(params)
	seenNow := map[string]bool{}
	var out []Play
	for _, e := range entries {
		if !mine(e, user) {
			continue
		}
		k := e.PlayerName + "|" + norm(e.Artist) + "|" + norm(e.Title)
		seenNow[k] = true
		a := r.act[k]
		// a track on repeat stays in the list: when the server says it (re)started long after our start, count a new play
		if a != nil && a.done && e.MinutesAgo != nil && t.Sub(a.start)-time.Duration(*e.MinutesAgo)*time.Minute > 100*time.Second {
			delete(r.act, k)
			a = nil
		}
		if a == nil {
			a = &active{start: t, last: t, e: e}
			r.act[k] = a
		}
		if !strings.EqualFold(e.State, "paused") {
			a.played += t.Sub(a.last)
		}
		a.last = t
		if !a.done && a.played >= threshold(e.Duration) {
			a.done = true
			var artists []string
			for _, a := range e.Artists {
				if a.Name != "" {
					artists = append(artists, a.Name)
				}
			}
			out = append(out, Play{Artist: e.Artist, Artists: artists, Title: e.Title, Album: e.Album, Player: e.PlayerName, Start: a.start, Duration: e.Duration, CoverArt: e.CoverArt})
		}
	}
	for k := range r.act {
		if !seenNow[k] {
			delete(r.act, k)
		}
	}
	return out
}

// Watch polls until stop closes, faster while something plays.
func (r *Resolver) Watch(stop <-chan struct{}) {
	if r == nil {
		return
	}
	for {
		wait := 30 * time.Second
		if n, err := r.poll(context.Background()); err != nil {
			wait = time.Minute
		} else if n > 0 {
			wait = 10 * time.Second
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
	}
}

func norm(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(s) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return b.String()
}
