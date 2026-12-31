package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// ListenBrainz-compatible endpoints. Clients (multi-scrobbler, Navidrome, Jellyfin plugins, ...) use any of
// these base paths, so all of them are registered.
var lbPrefixes = []string{"/apis/listenbrainz/1", "/apis/listenbrainz", "/1"}

func (s *Server) routesLB(mux *http.ServeMux) {
	for _, p := range lbPrefixes {
		mux.HandleFunc("GET "+p+"/validate-token", s.lbValidate)
		mux.HandleFunc("POST "+p+"/submit-listens", s.lbSubmit)
		mux.HandleFunc("GET "+p+"/user/{name}/playing-now", s.lbPlayingNow)
		mux.HandleFunc("GET "+p+"/user/{name}/listens", s.lbListens)
		mux.HandleFunc("OPTIONS "+p+"/submit-listens", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	}
}

func lbErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"code": code, "error": msg})
}

func (s *Server) username() string {
	if s.Cfg.Username != "" {
		return s.Cfg.Username
	}
	return s.St.Setting("username", "admin")
}

func (s *Server) lbValidate(w http.ResponseWriter, r *http.Request) {
	if !s.tokenAuth(r) {
		// ListenBrainz answers 200 with valid:false for a bad token on this endpoint
		jsonOK(w, map[string]any{"code": 401, "message": "Invalid authorization token.", "valid": false})
		return
	}
	jsonOK(w, map[string]any{"code": 200, "message": "Token valid.", "valid": true, "user_name": s.username()})
}

type lbInfo struct {
	ArtistMBIDs      []string `json:"artist_mbids"`
	ArtistNames      []string `json:"artist_names"`
	SpotifyArtistIDs []string `json:"spotify_artist_ids"`
	RecordingMBID    string   `json:"recording_mbid"`
	ReleaseMBID      string   `json:"release_mbid"`
	DurationMS       float64  `json:"duration_ms"`
	Duration         float64  `json:"duration"`
	TrackDuration    float64  `json:"track_length"`
	SubmissionClient string   `json:"submission_client"`
	MediaPlayer      string   `json:"media_player"`
	MusicService     string   `json:"music_service"`
	MusicServiceName string   `json:"music_service_name"`
	OriginURL        string   `json:"origin_url"`
}

type lbItem struct {
	ListenedAt    *float64 `json:"listened_at"` // some clients send 1700000000.0
	TrackMetadata struct {
		ArtistName     string `json:"artist_name"`
		TrackName      string `json:"track_name"`
		ReleaseName    string `json:"release_name"`
		AdditionalInfo lbInfo `json:"additional_info"`
	} `json:"track_metadata"`
}

type lbBody struct {
	ListenType string   `json:"listen_type"`
	Payload    []lbItem `json:"payload"`
}

func (it lbItem) toListen(client string) store.Listen {
	m, a := it.TrackMetadata, it.TrackMetadata.AdditionalInfo
	dur := 0
	switch {
	case a.DurationMS > 0:
		dur = int(math.Round(a.DurationMS / 1000))
	case a.Duration > 0:
		dur = int(math.Round(a.Duration))
	case a.TrackDuration > 0:
		dur = int(math.Round(a.TrackDuration))
	}
	c := a.SubmissionClient
	if c == "" {
		c = a.MediaPlayer
	}
	if c == "" {
		c = client
	}
	l := store.Listen{Artists: lbArtists(m.ArtistName, a), ArtistMBIDs: a.ArtistMBIDs,
		Exact: len(a.ArtistNames) > 1 || len(a.SpotifyArtistIDs) > 0, Track: m.TrackName, Album: m.ReleaseName,
		TrackMBID: a.RecordingMBID, AlbumMBID: a.ReleaseMBID, Client: c, Duration: dur}
	if it.ListenedAt != nil {
		l.TS = int64(*it.ListenedAt)
	}
	return l
}

// dupWindow: the same track within its own length counts as one play. Navidrome stamps a listen with the
// moment it ends, our own now-playing check with the moment it began, so they differ by about the track length.
func dupWindow(durationSec int) int64 {
	if durationSec <= 0 {
		return 300
	}
	return int64(durationSec) + 30
}

// PhoneKeyLabel is the name of the API key the Android app makes for itself (see android/.../MediaListener.java).
const PhoneKeyLabel = "Playtrail Android"

// isRelayName: keys named after a relay carry the real source in the payload, so the key name must not win.
func isRelayName(l string) bool {
	l = strings.ToLower(strings.NewReplacer("-", "", " ", "", "_", "").Replace(l))
	return l == "multiscrobbler" || l == "listenbrainz"
}

func (s *Server) lbSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.tokenAuth(r) {
		lbErr(w, 401, "Invalid authorization token.")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
	if err != nil {
		lbErr(w, 400, "Request body too large or unreadable.")
		return
	}
	var b lbBody
	if err := json.Unmarshal(raw, &b); err != nil {
		lbErr(w, 400, "Invalid JSON.")
		return
	}
	if len(b.Payload) == 0 || len(b.Payload) > 1000 {
		lbErr(w, 400, "payload must contain 1 to 1000 listens.")
		return
	}
	switch b.ListenType {
	case "single", "import", "playing_now":
	default:
		lbErr(w, 400, "listen_type must be single, import or playing_now.")
		return
	}
	label := s.tokenLabel(r)
	prepared := make([]store.Listen, 0, len(b.Payload))
	viaND := map[int]bool{} // index in prepared: played via Navidrome, so its cover comes from there
	for i, it := range b.Payload {
		l := it.toListen("listenbrainz")
		sent := l.Client
		viaNavidrome := strings.EqualFold(sent, "navidrome") || strings.EqualFold(label, "navidrome")
		// the key's name wins ("Sonora" stays "Sonora"), except for a relay such as multi-scrobbler
		// the Android app's key covers several players, so its listens keep the app named in the payload
		if label != "" && !isRelayName(label) && label != PhoneKeyLabel {
			l.Client = label
		}
		// when it comes through a relay, the payload knows better than the key where it was played
		if svc := lbService(it.TrackMetadata.AdditionalInfo); svc != "" {
			l.Client = svc
		}
		// Navidrome reports everything as "Navidrome"; the now-playing list knows which app it was
		if (strings.EqualFold(l.Client, "navidrome") || viaNavidrome) && len(l.Artists) > 0 {
			if p := s.Players.Player(r.Context(), l.Artists[0], l.Track); p != "" {
				l.Client = p
			}
		}
		l.Track = strings.TrimSpace(l.Track)
		if b.ListenType == "playing_now" {
			if l.Track == "" || len(l.Artists) == 0 {
				lbErr(w, 400, "Missing artist_name or track_name.")
				return
			}
		} else {
			if it.ListenedAt == nil {
				l.TS = 0
			}
			if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 {
				lbErr(w, 400, "Listen "+strconv.Itoa(i)+" needs artist_name, track_name and listened_at.")
				return
			}
			if l.TS > time.Now().Unix()+86400 { // same limit as an import: a day of clock drift, never milliseconds
				lbErr(w, 400, "Listen "+strconv.Itoa(i)+" has a listened_at in the future; send seconds since 1970.")
				return
			}
		}
		// Navidrome passes on what the app reports as played, even one second past the halfway point. If
		// Playtrail saw the track play itself, only what it saw for long enough counts (recordPlay); if it saw
		// nothing (server hiccup, polling failed), the scrobble simply counts, so nothing gets lost.
		if b.ListenType == "single" && viaNavidrome && s.Players.Watching() && s.Players.Saw(l.Artists[0], l.Track, time.Unix(l.TS, 0).Add(-time.Minute)) {
			s.Log.Info("scrobble", "client", l.Client, "track", l.Track, "type", "single", "added", false, "reason", "navidrome watched")
			continue
		}
		if viaNavidrome {
			viaND[len(prepared)] = true
		}
		prepared = append(prepared, l)
	}

	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	added := 0
	defer func() {
		if added > 0 {
			s.Changed()
		}
	}()
	if b.ListenType == "import" { // one transaction for the whole batch: an import is many listens at once
		n, _, err := s.St.AddListensBatch(prepared, 0)
		s.Log.Info("import", "listens", len(prepared), "added", n, "err", err)
		if err != nil {
			lbErr(w, 500, "Could not save listens.")
			return
		}
		added += n
		for _, l := range prepared {
			if s.dropTidalSkips(l) {
				added++
			}
		}
		prepared = nil
		s.kickArt()
	}
	for i, l := range prepared {
		if b.ListenType == "playing_now" {
			s.Log.Info("now playing", "client", l.Client, "track", l.Track)
			tid, aid, sub, img, ok := s.St.FindNowPlaying(l)
			if !ok { // new here: make it now, so it has a page and a cover while it plays
				if err := s.St.AddUnplayed(l); err != nil {
					s.Log.Error("add now playing", "err", err)
				} else {
					added++ // the pages must refresh as well
					tid, aid, sub, img, ok = s.St.FindNowPlaying(l)
				}
			}
			if !ok || sub == "" {
				sub = strings.Join(l.Artists, ", ")
			}
			_ = s.St.SetNowPlay(tid, aid, l.Track, sub, img, l.Client, nowTTL(l.Duration))
			if n, err := s.St.DropUnplayed(filepath.Join(s.Cfg.DataDir, "images")); err != nil {
				s.Log.Error("drop skipped tracks", "err", err)
			} else {
				added += n
			}
			s.coverLater(l, viaND[i])
			continue
		}
		// the same track within a minute via two routes (e.g. Sonora and Navidrome) counts once
		ok, err := s.St.AddListenNear(l, dupWindow(l.Duration)) // imports went in above, all at once
		s.Log.Info("scrobble", "client", l.Client, "track", l.Track, "type", b.ListenType, "added", ok, "err", err)
		if err != nil {
			s.Log.Error("add listen", "err", err)
			lbErr(w, 500, "Could not save listen.")
			return
		}
		if ok {
			added++
		}
		s.coverLater(l, viaND[i])
		if s.dropTidalSkips(l) {
			added++ // the page must refresh as well
		}
	}
	s.enqueueRelay(raw, b.ListenType == "playing_now")
	jsonOK(w, map[string]any{"status": "ok"})
}

// coverLater fetches the cover of a track that plays or just played: from Navidrome when it came from there, else online.
func (s *Server) coverLater(l store.Listen, viaNavidrome bool) {
	if viaNavidrome {
		s.navidromeCoverLater(l, "")
	} else {
		s.kickArt()
	}
}

// dropTidalSkips: Tidal also counts a track you skip after a second; the next track gives that away.
func (s *Server) dropTidalSkips(l store.Listen) bool {
	if !strings.EqualFold(l.Client, "tidal") {
		return false
	}
	n, err := s.St.DropSkipped(l.Client, l.TS)
	if err != nil {
		s.Log.Error("drop skipped", "err", err)
		return false
	}
	if n > 0 {
		s.Log.Info("skipped listens dropped", "client", l.Client, "count", n)
	}
	return n > 0
}

// nowTTL: how long "now playing" stays up without a new report. Clients only report at the start of a track,
// so the track length is the best guess; without it a short default keeps a stopped player from lingering.
// shortcut: pausing mid-track keeps it up until the track would have ended, upgrade if a client reports pause/stop.
func nowTTL(durationSec int) int {
	if durationSec > 0 {
		return durationSec + 10
	}
	return 240
}

func (s *Server) lbPlayingNow(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.LoginGate && !s.authed(r) && !s.tokenAuth(r) {
		lbErr(w, 401, "Login required.")
		return
	}
	p, _ := s.St.Now()
	payload := []any{}
	if p != nil {
		payload = append(payload, map[string]any{"playing_now": true, "track_metadata": map[string]any{"artist_name": p.Sub, "track_name": p.Title}})
	}
	jsonOK(w, map[string]any{"payload": map[string]any{"count": len(payload), "listens": payload, "playing_now": true, "user_id": r.PathValue("name")}})
}

// listenCount returns zero for the store default and caps oversized requests.
func listenCount(raw string) int {
	count, err := strconv.Atoi(raw)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0
	}
	return min(max(count, 0), 1000)
}

// lbListens lets clients (multi-scrobbler) read recent listens back to avoid scrobbling duplicates.
func (s *Server) lbListens(w http.ResponseWriter, r *http.Request) {
	if !s.tokenAuth(r) && !s.authed(r) {
		lbErr(w, 401, "Login required.")
		return
	}
	q := r.URL.Query()
	num := func(k string) int64 { n, _ := strconv.ParseInt(q.Get(k), 10, 64); return n }
	rows, err := s.St.Listens(num("min_ts"), num("max_ts"), listenCount(q.Get("count")))
	if err != nil {
		s.Log.Error("lb listens", "err", err)
		lbErr(w, 500, "Could not read listens.")
		return
	}
	listens := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		listens = append(listens, map[string]any{"listened_at": x.TS, "user_name": r.PathValue("name"),
			"track_metadata": map[string]any{"artist_name": x.Artist, "track_name": x.Track, "release_name": x.Album, "additional_info": map[string]any{}}})
	}
	payload := map[string]any{"count": len(listens), "listens": listens, "user_id": r.PathValue("name")}
	if n := len(rows); n > 0 {
		payload["latest_listen_ts"], payload["oldest_listen_ts"] = rows[0].TS, rows[n-1].TS
	}
	jsonOK(w, map[string]any{"payload": payload})
}

// ---- relay: forward accepted submissions to another ListenBrainz-compatible server, with retry ----

func (s *Server) enqueueRelay(raw []byte, once bool) {
	if s.Cfg.RelayURL == "" || !s.May("relay") { // off: what plays now is not sent later either
		return
	}
	// "now playing" is worthless after a few minutes: try once (tries=7 = last chance)
	tries := 0
	if once {
		tries = 7
	}
	if _, err := s.St.DB.Exec(`INSERT INTO relay_queue(body,tries,next_try) VALUES(?,?,0)`, string(raw), tries); err != nil {
		s.Log.Error("relay enqueue", "err", err)
	}
}

// RunRelay delivers queued submissions until ctx ends. Backoff grows per failed try; after 8 tries the item is dropped.
func (s *Server) RunRelay(stop <-chan struct{}) {
	if s.Cfg.RelayURL == "" {
		return
	}
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.relayOnce()
		}
	}
}

func (s *Server) relayOnce() {
	if !s.May("relay") { // what was waiting stays, without using up its tries
		return
	}
	rows, err := s.St.DB.Query(`SELECT id,body,tries FROM relay_queue WHERE next_try<=? ORDER BY id LIMIT 20`, time.Now().Unix())
	if err != nil {
		return
	}
	type job struct {
		id    int64
		body  string
		tries int
	}
	var jobs []job
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.body, &j.tries) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		req, err := http.NewRequestWithContext(egress.To(s.Ctx(), "relay"), "POST", s.Cfg.RelayURL+"/submit-listens", bytes.NewReader([]byte(j.body)))
		if err != nil {
			s.Log.Warn("relay request", "id", j.id, "err", err)
			s.St.DB.Exec(`DELETE FROM relay_queue WHERE id=?`, j.id)
			continue
		}
		req.Header.Set("Authorization", "Token "+s.Cfg.RelayToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.HTTP.Do(req)
		page := false
		if err == nil {
			head, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			page = isWebPage(head) && (resp.StatusCode == 200 || resp.StatusCode == 403) // a bot check, not the API: not delivered
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		if page {
			// try again below
		} else if err == nil && resp.StatusCode < 300 || err == nil && resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 429 {
			// delivered, or rejected for good (retrying a 4xx never helps)
			s.St.DB.Exec(`DELETE FROM relay_queue WHERE id=?`, j.id)
			continue
		}
		if j.tries+1 >= 8 {
			s.Log.Warn("relay dropped after 8 tries", "id", j.id)
			s.St.DB.Exec(`DELETE FROM relay_queue WHERE id=?`, j.id)
			continue
		}
		wait := int64(60) << j.tries
		s.St.DB.Exec(`UPDATE relay_queue SET tries=tries+1,next_try=? WHERE id=?`, time.Now().Unix()+wait, j.id)
	}
}

// lbArtists trusts an explicit artist list, and splits Spotify's "A, B" only when the number of Spotify
// artist ids says it is really two artists ("Tyler, The Creator" has one id and stays whole).
func lbArtists(name string, a lbInfo) []string {
	if len(a.ArtistNames) > 0 {
		return a.ArtistNames
	}
	if n := len(a.SpotifyArtistIDs); n > 1 {
		if parts := strings.Split(name, ", "); len(parts) == n {
			return parts
		}
	}
	return textnorm.SplitArtists(name)
}

var lbServices = []struct{ host, name string }{
	{"spotify.com", "Spotify"}, {"tidal.com", "Tidal"}, {"music.apple.com", "Apple Music"}, {"deezer.com", "Deezer"},
	{"music.youtube.com", "YouTube Music"}, {"youtube.com", "YouTube"}, {"soundcloud.com", "SoundCloud"}, {"bandcamp.com", "Bandcamp"},
}

// lbService names where a relayed listen was played, or "" when the payload does not say. Only listens passed
// on by multi-scrobbler count: an app that submits itself keeps the name of its key.
func lbService(a lbInfo) string {
	if !isRelayName(a.SubmissionClient) {
		return ""
	}
	return serviceIn(a)
}

// serviceIn reads the streaming service from the payload (music_service, origin_url or music_service_name).
func serviceIn(a lbInfo) string {
	var originHost string
	if u, err := url.Parse(a.OriginURL); err == nil {
		originHost = u.Hostname()
	}
	for _, host := range []string{a.MusicService, originHost} {
		host = strings.ToLower(host)
		// the longest name comes first in the list, so music.youtube.com does not become "YouTube"
		for _, v := range lbServices {
			if host == v.host || strings.HasSuffix(host, "."+v.host) {
				return v.name
			}
		}
	}
	// multi-scrobbler puts the original sender in music_service_name
	for _, v := range lbServices {
		if strings.EqualFold(a.MusicServiceName, v.name) {
			return v.name
		}
	}
	// Last.fm does not remember which app played it
	if strings.Contains(strings.ToLower(a.MusicServiceName), "lastfm importer") {
		return "Last.fm"
	}
	return ""
}
