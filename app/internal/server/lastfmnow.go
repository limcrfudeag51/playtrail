package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// What plays right now according to Last.fm. It is only asked while somebody has a page open: every /now request
// calls watchLastfm, which asks at most once per fmNowEvery. Last.fm tells which track plays, not since when.

const (
	fmNowEvery  = 10 * time.Second
	fmNowRetry  = time.Minute // after an error
	fmNowClient = "Last.fm"
	fmNowSwitch = "follow_fm_now"  // "0" is off
	fmNowHalf   = "follow_fm_half" // "1": the player dates scrobbles halfway
)

// fmPlaying is the track Last.fm named last. start is 0 when nobody saw it begin and it cannot be worked out.
type fmPlaying struct {
	mu    sync.Mutex
	next  time.Time // not asked again before this
	seen  time.Time // the last answer
	track string
	start int64
}

func (s *Server) fmNowOn() bool {
	return s.St.Setting(fmFollow.k("user"), "") != "" && s.St.Setting(fmNowSwitch, "") != "0" && s.May(fmFollow.path)
}

// watchLastfm asks Last.fm in the background; the page sees the answer the next time it asks what plays.
func (s *Server) watchLastfm() {
	s.fmNow.mu.Lock()
	due := !time.Now().Before(s.fmNow.next)
	if due {
		s.fmNow.next = time.Now().Add(fmNowEvery)
	}
	s.fmNow.mu.Unlock()
	if due && s.fmNowOn() {
		s.jobs.Go(func() { s.askLastfmNow(s.Ctx()) })
	}
}

func (s *Server) askLastfmNow(ctx context.Context) {
	user, key := s.St.Setting(fmFollow.k("user"), ""), s.fmKey()
	tracks, _, err := s.fetchFM(ctx, user, key, 0, 1, 1) // the playing track comes on top of the one scrobble asked for
	s.fmNow.mu.Lock()
	defer s.fmNow.mu.Unlock()
	if err != nil {
		s.fmNow.next = time.Now().Add(fmNowRetry)
		return
	}
	watched := time.Since(s.fmNow.seen) < 3*fmNowEvery
	s.fmNow.seen = time.Now()
	var playing, last *fmTrack
	for i := range tracks {
		if tracks[i].Date == nil {
			playing = &tracks[i]
		} else if last == nil {
			last = &tracks[i]
		}
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	if !s.fmNowOn() { // switched off meanwhile
		return
	}
	shown, _ := s.St.Now()
	if shown != nil && shown.Client != fmNowClient { // a player that reports here itself knows better
		s.fmNow.track = ""
		return
	}
	if playing == nil {
		s.fmNow.track = ""
		_ = s.St.ClearNow(fmNowClient)
		return
	}
	id := playing.id()
	same := shown != nil && s.fmNow.track == id
	if !same {
		s.fmNow.track, s.fmNow.start = id, 0
		if s.nowPlaying(fmNowListen(*playing)) > 0 {
			s.Changed()
		}
		if shown, _ = s.St.Now(); shown == nil {
			return
		}
		if shown.Length == 0 && shown.TrackID > 0 {
			shown.Length = s.fmLength(ctx, key, *playing)
			_ = s.St.SetLength(shown.TrackID, shown.Length)
		}
		s.kickArt()
	}
	now, length := time.Now().Unix(), int64(shown.Length)
	if s.fmNow.start > 0 && now-s.fmNow.start > length+30 {
		s.fmNow.start = 0 // paused for a while, or on repeat
	}
	s.fmLearnDates(now, length, id, last)
	if s.fmNow.start == 0 {
		s.fmNow.start = s.fmStart(now, length, id, last, watched && !same)
	}
	ttl := nowTTL(shown.Length)
	if s.fmNow.start > 0 {
		shown.TS = s.fmNow.start
		ttl = int(max(s.fmNow.start+int64(ttl)-now, 30))
	}
	_ = s.St.KeepNow(shown.TS, ttl)
}

// fmHalfway is when a track counts as played: at half of it, or after four minutes.
func fmHalfway(length int64) int64 { return min(length/2, 240) }

// fmLearnDates finds out how the user's player dates its scrobbles. They belong at the beginning of the track and come
// in halfway; one that is there earlier (Plex) carries the time it was sent.
func (s *Server) fmLearnDates(now, length int64, id string, last *fmTrack) {
	if last == nil || last.id() != id || length == 0 {
		return
	}
	l, _ := fmListen(*last)
	age, half := now-l.TS, s.St.Setting(fmNowHalf, "")
	switch start := s.fmNow.start; {
	case age >= 0 && age < fmHalfway(length)-20 && half != "1":
		_ = s.St.SetSetting(fmNowHalf, "1")
	case start > 0 && max(l.TS-start, start-l.TS) <= 20 && half == "1":
		_ = s.St.SetSetting(fmNowHalf, "0")
	}
}

// fmStart works out when the playing track began, 0 when it cannot: from Playtrail having seen it come up, from its own
// scrobble, or from when the track before it was over.
func (s *Server) fmStart(now, length int64, id string, last *fmTrack, cameUp bool) int64 {
	if cameUp {
		return now
	}
	if last == nil {
		return 0
	}
	l, _ := fmListen(*last)
	start, lastLength := l.TS, length
	if last.id() != id {
		tid, _, _, _, _ := s.St.FindNowPlaying(l)
		lastLength = int64(s.St.Length(tid))
	}
	if s.St.Setting(fmNowHalf, "") == "1" {
		start -= fmHalfway(lastLength)
	}
	if last.id() != id {
		start += lastLength
	}
	if lastLength == 0 || start > now || now-start >= length {
		return 0
	}
	return start
}

func (t fmTrack) id() string { return t.Artist.Text + "\x00" + t.Name }

func fmNowListen(t fmTrack) store.Listen {
	return store.Listen{Artists: textnorm.SplitArtists(t.Artist.Text), Track: t.Name, Album: t.Album.Text,
		TrackMBID: t.MBID, AlbumMBID: t.Album.MBID, Client: fmNowClient}
}

// fmLength asks Last.fm how long a track is, in seconds; 0 when it does not know.
func (s *Server) fmLength(ctx context.Context, key string, t fmTrack) int {
	q := url.Values{"method": {"track.getInfo"}, "artist": {t.Artist.Text}, "track": {t.Name}, "autocorrect": {"1"}, "api_key": {key}, "format": {"json"}}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	var body struct {
		Track struct {
			Duration string `json:"duration"` // milliseconds
		} `json:"track"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body) != nil {
		return 0
	}
	ms, _ := strconv.Atoi(body.Track.Duration)
	return max(ms/1000, 0)
}

// nowPlaying shows a track as playing; it returns how much changed in the library, so the pages refresh as well.
func (s *Server) nowPlaying(l store.Listen) (changed int) {
	tid, aid, sub, img, ok := s.St.FindNowPlaying(l)
	if !ok { // new here: make it now, so it has a page and a cover while it plays
		if err := s.St.AddUnplayed(l); err != nil {
			s.Log.Error("add now playing", "err", err)
		} else {
			changed++
			tid, aid, sub, img, ok = s.St.FindNowPlaying(l)
		}
	}
	if !ok || sub == "" {
		sub = strings.Join(l.Artists, ", ")
	}
	if tid > 0 && l.Duration > 0 {
		_ = s.St.SetLength(tid, l.Duration)
	}
	_ = s.St.SetNowPlay(tid, aid, l.Track, sub, img, l.Client, nowTTL(l.Duration))
	n, err := s.St.DropUnplayed(filepath.Join(s.Cfg.DataDir, "images"))
	if err != nil {
		s.Log.Error("drop skipped tracks", "err", err)
		return changed
	}
	return changed + n
}

// apiNow tells what plays, for how many seconds already ("elapsed", when known) and when the lists changed ("ver").
func (s *Server) apiNow(w http.ResponseWriter, _ *http.Request) {
	s.watchLastfm()
	n, _ := s.St.Now()
	if n != nil && s.Players.Paused(n.Sub, n.Title) {
		n = nil // paused in the player: do not show as "now"
	}
	out := map[string]any{"now": n, "ver": s.ver.Load()} // ver goes up on every change, so the page knows when to reload the list
	if n != nil && n.Length > 0 && s.startKnown(n) {
		out["elapsed"] = min(max(time.Now().Unix()-n.TS, 0), int64(n.Length))
	}
	jsonOK(w, out)
}

func (s *Server) startKnown(n *store.Play) bool {
	if n.Client != fmNowClient {
		return true // reported when it began
	}
	s.fmNow.mu.Lock()
	defer s.fmNow.mu.Unlock()
	return s.fmNow.start > 0
}

func (s *Server) setFMNow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	v := "1"
	if !in.On {
		v = "0"
	}
	if err := s.St.SetSetting(fmNowSwitch, v); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	if !in.On {
		_ = s.St.ClearNow(fmNowClient)
	}
	jsonOK(w, map[string]any{"ok": true, "playing": in.On})
}
