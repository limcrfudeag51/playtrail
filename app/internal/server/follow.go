package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// Following ListenBrainz or Last.fm: every few minutes Playtrail fetches the new listens of a user there, so
// whatever already scrobbles to it (Spotify through ListenBrainz, ListenBrainz Android, Web Scrobbler, Last.fm's
// own Spotify link) shows up here as well. ListenBrainz says which app played it; Last.fm does not.

var (
	lbAPI = "https://api.listenbrainz.org/1" // tests point these at a fake server
	fmAPI = "https://ws.audioscrobbler.com/2.0/"
)

const (
	// a listen can reach the service hours after it was played (Spotify's delay, a phone that was offline), so
	// each run looks back this far; what is already here counts once.
	// shortcut: a listen deleted here within the last 12 hours comes back; remember deletions if that bites.
	followLookback = 12 * 60 * 60
	lbPage         = 1000 // the most ListenBrainz returns at once
	fmPage         = 200  // the most Last.fm returns at once
)

// follower is one service to follow. Its settings are <pre>_user, _since (newest listen fetched), _floor
// (nothing older: the moment of connecting, or 0 for the whole history), _history (1: earlier listens were asked
// for too), _status and, for Last.fm, _key.
type follower struct {
	path, pre, name string
	// pull stores every listen after from, calling mark with the newest time stored so far; it returns how many were new
	pull func(s *Server, ctx context.Context, user string, from int64, still func() bool, mark func(int64)) (int, error)
	// check asks the service once, so a typo says so right away instead of failing quietly in the background
	check func(s *Server, ctx context.Context, user, key string) error
}

var (
	lbFollow  = follower{path: "listenbrainz", pre: "follow_lb", name: "ListenBrainz", pull: lbPull, check: lbCheck}
	fmFollow  = follower{path: "lastfm", pre: "follow_fm", name: "Last.fm", pull: fmPull, check: fmCheck}
	followers = []follower{lbFollow, fmFollow}
)

func (f follower) k(name string) string { return f.pre + "_" + name }

type followStatus struct {
	At    int64  `json:"at"`
	Added int    `json:"added"`
	Err   string `json:"error,omitempty"`
	Since int64  `json:"since,omitempty"` // failing since
	Wait  bool   `json:"wait,omitempty"`  // it passes by itself and has not lasted a day yet: no alarm
}

var (
	errLBNoUser = errors.New("There is no ListenBrainz user with that name.")
	errLBBusy   = errors.New("ListenBrainz is busy; Playtrail tries again in a few minutes.")
	errLBCheck  = errors.New("ListenBrainz is checking for bots right now, so nothing came in. Playtrail tries again by itself.")
	errFMBusy   = errors.New("Last.fm is busy; Playtrail tries again in a few minutes.")
	errFMKey    = errors.New("Last.fm does not accept this API key. Since December 2026 reading listens needs Last.fm Pro on the account that made the key.")
	fmKeyRe     = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
)

// passes reports whether the service only refused for now.
func passes(err error) bool {
	return errors.Is(err, errLBBusy) || errors.Is(err, errLBCheck) || errors.Is(err, errFMBusy)
}

// isWebPage: ListenBrainz now and then answers an API request with status 200 and a "Verifying your browser" page.
// Playtrail does not try to get past it; it asks again later.
func isWebPage(body []byte) bool { return bytes.HasPrefix(bytes.TrimSpace(body), []byte("<")) }

// followApp names the app a ListenBrainz listen was played in: the player the scrobbler names (ListenBrainz
// Android says "Plexamp"), else the streaming service (ListenBrainz's own Spotify reader, Web Scrobbler on
// bandcamp.com), else the scrobbler itself ("navidrome"). ListenBrainz's own names say nothing about the app.
func followApp(a lbInfo) string {
	if p := strings.TrimSpace(a.MediaPlayer); p != "" {
		return p
	}
	if svc := serviceIn(a); svc != "" {
		return svc
	}
	c := strings.TrimSpace(a.SubmissionClient)
	if strings.Contains(strings.ToLower(c), "lastfm importer") { // ListenBrainz copied it from Last.fm, which does not say the app
		return "Last.fm"
	}
	if c != "" && !strings.Contains(strings.ToLower(c), "listenbrainz") {
		return c
	}
	return "ListenBrainz"
}

// cleanUser checks a user name before it goes into a URL. MusicBrainz names may hold spaces and accents.
func cleanUser(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 64 || strings.ContainsAny(name, "/?#\\") {
		return "", false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return name, true
}

func (s *Server) getJSON(ctx context.Context, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	return s.HTTP.Do(req)
}

// ---------- ListenBrainz ----------

// fetchLB fetches up to count listens after `since` (oldest first, as ListenBrainz pages forward).
// wait says how long to pause before the next request when the rate limit is used up.
func (s *Server) fetchLB(ctx context.Context, user string, since int64, count int) (items []lbItem, wait time.Duration, err error) {
	u := lbAPI + "/user/" + url.PathEscape(user) + "/listens?count=" + strconv.Itoa(count)
	if since > 0 {
		u += "&min_ts=" + strconv.FormatInt(since, 10)
	}
	res, err := s.getJSON(egress.To(ctx, "listenbrainz"), u)
	if err != nil {
		return nil, 0, errors.New("Could not reach ListenBrainz.")
	}
	defer res.Body.Close()
	if secs, _ := strconv.Atoi(res.Header.Get("X-RateLimit-Reset-In")); res.Header.Get("X-RateLimit-Remaining") == "0" || res.StatusCode == 429 {
		wait = time.Duration(min(max(secs, 1), 60)) * time.Second
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, 0, errors.New("Could not reach ListenBrainz.")
	}
	if (res.StatusCode == 200 || res.StatusCode == 403) && isWebPage(raw) {
		return nil, 0, errLBCheck
	}
	switch res.StatusCode {
	case 200:
	case 404:
		return nil, 0, errLBNoUser
	case 429:
		return nil, wait, errLBBusy
	default:
		s.Log.Warn("follow listenbrainz", "status", res.StatusCode)
		return nil, 0, errors.New("ListenBrainz did not answer as expected; Playtrail tries again in a few minutes.")
	}
	var body struct {
		Payload struct {
			Listens []lbItem `json:"listens"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, 0, errors.New("ListenBrainz sent something Playtrail could not read.")
	}
	return body.Payload.Listens, wait, nil
}

func lbCheck(s *Server, ctx context.Context, user, _ string) error {
	_, _, err := s.fetchLB(ctx, user, 0, 1)
	return err
}

// lbPull pages through everything after from a thousand listens at a time, within ListenBrainz's rate limit.
func lbPull(s *Server, ctx context.Context, user string, from int64, still func() bool, mark func(int64)) (added int, err error) {
	from = max(from, 1) // without a start time ListenBrainz sends the newest listens instead of the oldest, and the rest would be skipped
	for still() {
		items, wait, err := s.fetchLB(ctx, user, from, lbPage)
		if errors.Is(err, errLBBusy) && wait > 0 && sleepCtx(ctx, wait) {
			continue
		}
		if err != nil || len(items) == 0 {
			return added, err
		}
		ls := make([]store.Listen, 0, len(items))
		for _, it := range items {
			if it.ListenedAt != nil {
				l := it.toListen("")
				l.Client = followApp(it.TrackMetadata.AdditionalInfo)
				ls = append(ls, l)
			}
		}
		n, newest := s.addFollowed(ls)
		added += n
		if newest <= from {
			return added, nil
		}
		from = newest // shortcut: listens sharing the exact second at the edge of a full page are skipped, rare enough to accept
		mark(newest)
		if len(items) < lbPage || (wait > 0 && !sleepCtx(ctx, wait)) {
			return added, nil
		}
	}
	return added, nil
}

// ---------- Last.fm ----------

type fmText struct {
	Text string `json:"#text"`
	MBID string `json:"mbid"`
}

type fmTrack struct {
	Artist fmText `json:"artist"`
	Album  fmText `json:"album"`
	Name   string `json:"name"`
	MBID   string `json:"mbid"`
	Date   *struct {
		UTS string `json:"uts"`
	} `json:"date"` // missing on the track that plays right now
}

// fetchFM fetches one page of scrobbles after `since`, newest first, and how many pages there are.
func (s *Server) fetchFM(ctx context.Context, user, key string, since int64, page, limit int) (tracks []fmTrack, pages int, err error) {
	q := url.Values{"method": {"user.getrecenttracks"}, "user": {user}, "api_key": {key}, "format": {"json"},
		"limit": {strconv.Itoa(limit)}, "page": {strconv.Itoa(page)}}
	if since > 0 {
		q.Set("from", strconv.FormatInt(since, 10))
	}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return nil, 0, errors.New("Could not reach Last.fm.") // never the error itself: its URL holds the key
	}
	defer res.Body.Close()
	var body struct {
		Error  int `json:"error"`
		Recent struct {
			Track json.RawMessage `json:"track"`
			Attr  struct {
				TotalPages string `json:"totalPages"`
			} `json:"@attr"`
		} `json:"recenttracks"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&body); err != nil {
		if res.StatusCode == 429 {
			return nil, 0, errFMBusy
		}
		return nil, 0, errors.New("Last.fm sent something Playtrail could not read.")
	}
	switch body.Error {
	case 0:
	case 6:
		return nil, 0, errors.New("There is no Last.fm user with that name.")
	case 17:
		return nil, 0, errors.New("This Last.fm profile hides what it listens to. Turn off \"Hide recent listening\" in Last.fm's privacy settings.")
	case 29, 8, 11, 16:
		return nil, 0, errFMBusy
	default: // 10 invalid key, 26 suspended key, and whatever Last.fm answers a key without Pro
		s.Log.Warn("follow last.fm", "error", body.Error)
		return nil, 0, errFMKey
	}
	// Last.fm sends a single track as an object instead of a list
	if raw := strings.TrimSpace(string(body.Recent.Track)); strings.HasPrefix(raw, "{") {
		var t fmTrack
		err = json.Unmarshal(body.Recent.Track, &t)
		tracks = []fmTrack{t}
	} else if raw != "" {
		err = json.Unmarshal(body.Recent.Track, &tracks)
	}
	if err != nil {
		return nil, 0, errors.New("Last.fm sent something Playtrail could not read.")
	}
	pages, _ = strconv.Atoi(body.Recent.Attr.TotalPages)
	return tracks, pages, nil
}

func (s *Server) fmKey() string {
	if k := s.St.Setting("follow_fm_key", ""); k != "" { // fmFollow.k("key"); spelled out to keep fmFollow free of a cycle
		return k
	}
	return s.Cfg.LastfmKey
}

func fmCheck(s *Server, ctx context.Context, user, key string) error {
	_, _, err := s.fetchFM(ctx, user, key, 0, 1, 1)
	return err
}

func fmListen(t fmTrack) (store.Listen, bool) {
	if t.Date == nil { // playing right now: it is scrobbled once it has played
		return store.Listen{}, false
	}
	ts, _ := strconv.ParseInt(t.Date.UTS, 10, 64)
	return store.Listen{Artists: textnorm.SplitArtists(t.Artist.Text), Track: t.Name, Album: t.Album.Text,
		TrackMBID: t.MBID, AlbumMBID: t.Album.MBID, TS: ts, Client: "Last.fm"}, true
}

// fmPull reads the pages from the last (oldest) to the first, so the newest time only moves forward.
func fmPull(s *Server, ctx context.Context, user string, from int64, still func() bool, mark func(int64)) (added int, err error) {
	key := s.fmKey()
	if key == "" {
		return 0, errors.New("Enter a Last.fm API key.")
	}
	_, pages, err := s.fetchFM(ctx, user, key, from, 1, fmPage)
	retries := 3
	for page := pages; err == nil && page >= 1 && still(); page-- {
		var tracks []fmTrack
		tracks, _, err = s.fetchFM(ctx, user, key, from, page, fmPage)
		if errors.Is(err, errFMBusy) && retries > 0 && sleepCtx(ctx, 10*time.Second) {
			page, err, retries = page+1, nil, retries-1 // the same page once more
			continue
		}
		ls := make([]store.Listen, 0, len(tracks))
		for _, t := range tracks {
			if l, ok := fmListen(t); ok {
				ls = append(ls, l)
			}
		}
		n, newest := s.addFollowed(ls)
		added += n
		mark(newest)
		if page > 1 && !sleepCtx(ctx, 250*time.Millisecond) { // Last.fm asks for a few requests a second at most
			break
		}
	}
	return added, err
}

// ---------- shared ----------

// addFollowed stores fetched listens; the same play that also came in directly (Navidrome, the Android app)
// counts once. It returns how many were new and the newest time.
func (s *Server) addFollowed(ls []store.Listen) (added int, newest int64) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	limit := time.Now().Unix() + 86400
	for _, l := range ls {
		newest = max(newest, l.TS)
		if l.TS <= 0 || l.TS > limit {
			continue
		}
		ok, err := s.St.AddListenNear(l, dupWindow(l.Duration))
		if err != nil && !errors.Is(err, store.ErrInvalid) {
			s.Log.Error("follow", "client", l.Client, "err", err)
		}
		if ok {
			added++
		}
	}
	return added, newest
}

// followOnce fetches everything new since the last run of one service. It reports false when a run was already going.
func (s *Server) followOnce(ctx context.Context, f follower) bool {
	user := s.St.Setting(f.k("user"), "")
	if user == "" || !s.May(f.path) {
		return true
	}
	if _, busy := s.following.LoadOrStore(f.pre, true); busy {
		return false
	}
	defer s.following.Delete(f.pre)
	since, _ := strconv.ParseInt(s.St.Setting(f.k("since"), "0"), 10, 64)
	floor, _ := strconv.ParseInt(s.St.Setting(f.k("floor"), "0"), 10, 64)
	still := func() bool { return ctx.Err() == nil && s.St.Setting(f.k("user"), "") == user && s.May(f.path) } // not disconnected or switched off meanwhile
	mark := func(newest int64) {
		if newest > since {
			since = newest
			_ = s.St.SetSetting(f.k("since"), strconv.FormatInt(since, 10))
			s.Changed() // a long first run shows up while it goes
		}
	}
	added, err := f.pull(s, ctx, user, max(since-followLookback, floor, 0), still, mark)
	if !still() {
		return true
	}
	st := followStatus{At: time.Now().Unix(), Added: added}
	if err != nil {
		var prev followStatus
		_ = json.Unmarshal([]byte(s.St.Setting(f.k("status"), "")), &prev)
		if st.Since = prev.Since; st.Since == 0 {
			st.Since = st.At
		}
		st.Err, st.Wait = err.Error(), passes(err) && st.At-st.Since < 86400
	}
	b, _ := json.Marshal(st)
	_ = s.St.SetSetting(f.k("status"), string(b))
	if added > 0 {
		s.Log.Info("follow", "service", f.name, "added", added)
		s.kickArt()
	}
	return true
}

// sleepCtx waits d, or less when ctx ends; it reports whether the full wait passed.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// RunFollow keeps up with the followed services every two minutes.
func (s *Server) RunFollow(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(s.Ctx())
	defer cancel()
	go func() { <-stop; cancel() }()
	if !sleepCtx(ctx, 10*time.Second) { // let the server start first
		return
	}
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for {
		for _, f := range followers {
			s.followOnce(ctx, f)
		}
		s.syncLoved(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// followNow fetches right away and answers like getFollow. A long history goes on in the background ("running").
func (s *Server) followNow(f follower) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.St.Setting(f.k("user"), "") == "" {
			jsonErr(w, 409, "Not connected")
			return
		}
		if !s.May(f.path) {
			jsonErr(w, 409, offMsg)
			return
		}
		done := make(chan bool, 1)
		s.jobs.Go(func() { done <- s.followOnce(s.Ctx(), f) })
		select {
		case ran := <-done:
			if ran {
				s.getFollow(f)(w, r)
				return
			}
		case <-time.After(10 * time.Second):
		}
		jsonOK(w, map[string]any{"running": true})
	}
}

func (s *Server) getFollow(f follower) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		out := map[string]any{"user": s.St.Setting(f.k("user"), ""), "off": !s.May(f.path)}
		var st followStatus
		if json.Unmarshal([]byte(s.St.Setting(f.k("status"), "")), &st) == nil && st.At > 0 {
			out["status"] = st
		}
		// what was chosen when connecting; before _history existed only the whole history (floor 0) can be told apart
		if floor, h := s.St.Setting(f.k("floor"), ""), s.St.Setting(f.k("history"), ""); h == "1" || h == "" && floor == "0" {
			out["history"] = true
			out["from"], _ = strconv.ParseInt(floor, 10, 64)
		}
		if f.pre == fmFollow.pre { // only whether there is a key, never the key
			out["hasKey"], out["serverKey"] = s.St.Setting(f.k("key"), "") != "", s.Cfg.LastfmKey != ""
			out["loved"] = s.lovedState()
		}
		jsonOK(w, out)
	}
}

func (s *Server) setFollow(f follower) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			User    string `json:"user"`
			APIKey  string `json:"apiKey"`  // Last.fm only; empty keeps the saved one or uses the server's
			History bool   `json:"history"` // also fetch the listens from before today
			From    int64  `json:"from"`    // with history: start at this unix time; 0 is everything
		}
		if !decode(w, r, &in) {
			return
		}
		user, ok := cleanUser(in.User)
		if !ok {
			jsonErr(w, 400, "Enter your "+f.name+" user name.")
			return
		}
		set := map[string]string{f.k("user"): user}
		key := ""
		if f.pre == fmFollow.pre {
			key = strings.TrimSpace(in.APIKey)
			if key != "" && !fmKeyRe.MatchString(key) {
				jsonErr(w, 400, "A Last.fm API key is 32 letters and digits.")
				return
			}
			if key != "" {
				set[f.k("key")] = key
			} else if key = s.fmKey(); key == "" {
				jsonErr(w, 400, "Enter a Last.fm API key.")
				return
			}
		}
		if s.St.Setting(f.k("user"), "") == "" { // a new connection starts switched on
			_ = s.St.DeleteSetting(offOne + f.path)
		}
		if !s.May(f.path) {
			jsonErr(w, 409, offMsg)
			return
		}
		if err := f.check(s, r.Context(), user, key); err != nil && !passes(err) { // refused for now: connect anyway, the next run tells
			jsonErr(w, 400, err.Error())
			return
		}
		if old := s.St.Setting(f.k("user"), ""); f.pre == fmFollow.pre && (old != user || in.APIKey != "") {
			if err := s.forgetLovedSync(); err != nil {
				jsonErr(w, 500, "Saving failed")
				return
			}
		}
		// reconnecting the same name carries on where it was, so nothing in between goes missing
		set[f.k("history")] = "0"
		if in.History {
			set[f.k("history")] = "1"
			from := strconv.FormatInt(min(max(in.From, 0), time.Now().Unix()), 10)
			set[f.k("since")], set[f.k("floor")] = from, from
		} else if user != s.St.Setting(f.k("user"), "") {
			now := strconv.FormatInt(time.Now().Unix(), 10)
			set[f.k("since")], set[f.k("floor")] = now, now
		}
		for k, v := range set {
			if err := s.St.SetSetting(k, v); err != nil {
				jsonErr(w, 500, "Saving failed")
				return
			}
		}
		_ = s.St.DeleteSetting(f.k("status"))
		s.jobs.Go(func() {
			s.followOnce(s.Ctx(), f)
			if f.pre == fmFollow.pre {
				s.syncLoved(s.Ctx())
			}
		})
		jsonOK(w, map[string]any{"ok": true, "user": user})
	}
}

func (s *Server) clearFollow(f follower) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		for _, k := range []string{"user", "since", "floor", "history", "status", "key"} {
			if err := s.St.DeleteSetting(f.k(k)); err != nil {
				jsonErr(w, 500, "Saving failed")
				return
			}
		}
		if f.pre == fmFollow.pre {
			if err := s.forgetLovedSync(); err != nil {
				jsonErr(w, 500, "Saving failed")
				return
			}
		}
		jsonOK(w, map[string]any{"ok": true})
	}
}
