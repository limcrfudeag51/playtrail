package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"playtrail/internal/store"
)

func followServer(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, Config{DataDir: t.TempDir()}, fstest.MapFS{"index.html": {Data: []byte("x")}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// fakeLB serves the listens like ListenBrainz: after min_ts the oldest, without min_ts the newest, at most count, newest on top.
func fakeLB(t *testing.T, listens []map[string]any, before func(w http.ResponseWriter) bool) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if before != nil && before(w) {
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/user/listener/") {
			http.Error(w, `{"error":"Cannot find user"}`, 404)
			return
		}
		minTS, _ := strconv.ParseInt(r.URL.Query().Get("min_ts"), 10, 64)
		count, _ := strconv.Atoi(r.URL.Query().Get("count"))
		var out []map[string]any
		for _, l := range listens {
			if l["listened_at"].(int64) > minTS {
				out = append(out, l)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["listened_at"].(int64) < out[j]["listened_at"].(int64) })
		if n := min(count, len(out)); minTS > 0 {
			out = out[:n]
		} else {
			out = out[len(out)-n:]
		}
		sort.Slice(out, func(i, j int) bool { return out[i]["listened_at"].(int64) > out[j]["listened_at"].(int64) })
		json.NewEncoder(w).Encode(map[string]any{"payload": map[string]any{"count": len(out), "listens": out}})
	}))
	t.Cleanup(srv.Close)
	old := lbAPI
	lbAPI = srv.URL
	t.Cleanup(func() { lbAPI = old })
}

func lbListen(ts int64, artist, track string, info map[string]any) map[string]any {
	return map[string]any{"listened_at": ts, "track_metadata": map[string]any{"artist_name": artist, "track_name": track, "release_name": "Album", "additional_info": info}}
}

func TestFollowAppNamesWherePlayed(t *testing.T) {
	cases := []struct {
		info lbInfo
		want string
	}{
		{lbInfo{SubmissionClient: "listenbrainz", MusicService: "spotify.com"}, "Spotify"},                  // ListenBrainz's own Spotify reader
		{lbInfo{SubmissionClient: "ListenBrainz Archive Importer", MusicService: "spotify.com"}, "Spotify"}, // an imported Spotify history
		{lbInfo{SubmissionClient: "ListenBrainz Android", MediaPlayer: "Plexamp"}, "Plexamp"},
		{lbInfo{SubmissionClient: "foo_listenbrainz2", MediaPlayer: "foobar2000"}, "foobar2000"},
		{lbInfo{SubmissionClient: "Web Scrobbler", MusicServiceName: "Bandcamp", OriginURL: "https://x.bandcamp.com/track/y"}, "Bandcamp"},
		{lbInfo{SubmissionClient: "navidrome"}, "navidrome"},
		{lbInfo{SubmissionClient: "ListenBrainz lastfm importer v2"}, "Last.fm"},
		{lbInfo{SubmissionClient: "listenbrainz web"}, "ListenBrainz"},
		{lbInfo{}, "ListenBrainz"},
	}
	for _, c := range cases {
		if got := followApp(c.info); got != c.want {
			t.Errorf("followApp(%+v) = %q, want %q", c.info, got, c.want)
		}
	}
}

func TestFollowFetchesEverythingOnceWithItsApp(t *testing.T) {
	s := followServer(t)
	const base = int64(1_700_000_000)
	var listens []map[string]any
	for i := range lbPage + 3 { // more than one page
		listens = append(listens, lbListen(base+int64(i)*600, "Artist", fmt.Sprintf("Track %d", i), map[string]any{"submission_client": "listenbrainz", "music_service": "spotify.com"}))
	}
	listens = append(listens, lbListen(base+5*600+20, "Artist", "Track 5", map[string]any{"submission_client": "ListenBrainz Android", "media_player": "Plexamp"})) // the same play once more
	fakeLB(t, listens, nil)
	// that play also came in directly, 20 seconds off: it must stay one listen
	if _, err := s.St.AddListenNear(store.Listen{Artists: []string{"Artist"}, Track: "Track 7", Album: "Album", TS: base + 7*600 + 20, Client: "Navidrome"}, 300); err != nil {
		t.Fatal(err)
	}
	s.St.SetSetting(lbFollow.k("user"), "listener")
	s.St.SetSetting(lbFollow.k("since"), "0")
	s.followOnce(context.Background(), lbFollow)

	n, _, _, _, err := s.St.Counts()
	if err != nil || n != lbPage+3 {
		t.Fatalf("listens = %d (%v), want %d: every play once", n, err, lbPage+3)
	}
	var spotify int
	s.St.DB.QueryRow(`SELECT count(*) FROM listens WHERE client='Spotify'`).Scan(&spotify)
	if spotify != lbPage+1 { // Track 7 stays Navidrome; Track 5 is one play, under the app of the scrobble stored first
		t.Errorf("%d listens say Spotify, want %d", spotify, lbPage+1)
	}
	if since := s.St.Setting(lbFollow.k("since"), ""); since != strconv.FormatInt(base+int64(lbPage+2)*600, 10) {
		t.Errorf("since = %s, want the newest listen", since)
	}
	var st followStatus
	json.Unmarshal([]byte(s.St.Setting(lbFollow.k("status"), "")), &st)
	if st.Added != lbPage+2 || st.Err != "" {
		t.Errorf("status = %+v", st)
	}
	s.followOnce(context.Background(), lbFollow) // nothing new
	json.Unmarshal([]byte(s.St.Setting(lbFollow.k("status"), "")), &st)
	if st.Added != 0 {
		t.Errorf("a second run added %d", st.Added)
	}
}

func TestFollowWaitsWhenListenBrainzIsBusy(t *testing.T) {
	s := followServer(t)
	var calls atomic.Int32
	fakeLB(t, []map[string]any{lbListen(1_700_000_000, "Artist", "Track", nil)}, func(w http.ResponseWriter) bool {
		if calls.Add(1) == 1 {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset-In", "1")
			w.WriteHeader(429)
			return true
		}
		return false
	})
	s.St.SetSetting(lbFollow.k("user"), "listener")
	s.followOnce(context.Background(), lbFollow)
	if n, _, _, _, _ := s.St.Counts(); n != 1 {
		t.Fatalf("listens = %d after a 429, want 1", n)
	}
}

// ListenBrainz sometimes answers with a page that checks for bots: nothing is lost, connecting still works and
// what was chosen stays visible.
func TestFollowBotCheckPasses(t *testing.T) {
	s := followServer(t)
	blocked := true
	page := func(w http.ResponseWriter) bool {
		if blocked {
			fmt.Fprint(w, "<!DOCTYPE html><title>Verifying your browser</title>")
		}
		return blocked
	}
	fakeLB(t, []map[string]any{lbListen(1_700_000_000, "Artist", "Track", nil)}, page)
	rr := httptest.NewRecorder()
	s.setFollow(lbFollow)(rr, httptest.NewRequest("POST", "/api/v1/follow/listenbrainz", strings.NewReader(`{"user":"listener","history":true,"from":1600000000}`)))
	s.Wait()
	get := func() (out struct {
		User    string
		History bool
		From    int64
		Status  followStatus
	}) {
		rr := httptest.NewRecorder()
		s.getFollow(lbFollow)(rr, httptest.NewRequest("GET", "/api/v1/follow/listenbrainz", nil))
		json.Unmarshal(rr.Body.Bytes(), &out)
		return out
	}
	if d := get(); rr.Code != 200 || d.User != "listener" || !d.History || d.From != 1_600_000_000 || d.Status.Err != errLBCheck.Error() || !d.Status.Wait {
		t.Fatalf("during the check: %d %+v", rr.Code, d)
	}
	b, _ := json.Marshal(followStatus{At: 1, Err: "x", Since: time.Now().Unix() - 90000})
	s.St.SetSetting(lbFollow.k("status"), string(b))
	s.followOnce(context.Background(), lbFollow)
	if get().Status.Wait {
		t.Error("after a day it must say that it does not work")
	}
	blocked = false
	s.followOnce(context.Background(), lbFollow)
	if d := get(); d.Status.Added != 1 || d.Status.Err != "" || d.Status.Since != 0 {
		t.Errorf("after the check: %+v", d.Status)
	}
}

// Switched off, a connection keeps everything; switched on again it fetches what was played meanwhile.
func TestFollowOffAndNow(t *testing.T) {
	s := followServer(t)
	now := time.Now().Unix()
	listens := []map[string]any{lbListen(now-60, "Artist", "One", nil)}
	var calls atomic.Int32
	fakeLB(t, listens, func(http.ResponseWriter) bool { calls.Add(1); return false })
	call := func(h http.HandlerFunc, body string) (int, string) {
		rr := httptest.NewRecorder()
		h(rr, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		s.Wait()
		return rr.Code, rr.Body.String()
	}
	count := func() int64 { n, _, _, _, _ := s.St.Counts(); return int64(n) }
	fetch := s.followNow(lbFollow)
	if code, _ := call(fetch, ""); code != 409 || calls.Load() != 0 {
		t.Errorf("not connected: %d after %d requests", code, calls.Load())
	}
	s.St.SetSetting(lbFollow.k("user"), "listener")
	s.St.SetSetting(lbFollow.k("floor"), strconv.FormatInt(now-3600, 10))
	if code, body := call(fetch, ""); code != 200 || !strings.Contains(body, `"added":1`) || count() != 1 {
		t.Fatalf("fetch now: %d %s", code, body)
	}
	call(s.setPrivacy, `{"service":"listenbrainz","on":false}`)
	since, n := s.St.Setting(lbFollow.k("since"), ""), calls.Load()
	if code, _ := call(fetch, ""); code != 409 || calls.Load() != n {
		t.Errorf("switched off: %d, and %d new requests", code, calls.Load()-n)
	}
	if s.St.Setting(lbFollow.k("user"), "") != "listener" || since == "" || s.St.Setting(lbFollow.k("since"), "") != since {
		t.Error("switching off must remember everything")
	}
	fakeLB(t, append(listens, lbListen(now-30, "Artist", "Meanwhile", nil)), nil)
	if call(s.setPrivacy, `{"service":"listenbrainz","on":true}`); count() != 2 {
		t.Errorf("%d listens after switching on, want 2", count())
	}
	// a run that is still going is not started twice
	s.following.Store(lbFollow.pre, true)
	if code, body := call(fetch, ""); code != 200 || !strings.Contains(body, `"running":true`) {
		t.Errorf("busy: %d %s", code, body)
	}
	s.following.Delete(lbFollow.pre)
	// switched off, disconnected and connected again: on
	call(s.setPrivacy, `{"service":"listenbrainz","on":false}`)
	call(s.clearFollow(lbFollow), "")
	if code, body := call(s.setFollow(lbFollow), `{"user":"listener"}`); code != 200 || !s.May("listenbrainz") {
		t.Errorf("connecting anew: %d %s", code, body)
	}
}

// A page instead of the API's answer is not a delivery: the listen stays queued.
func TestRelayKeepsListenDuringBotCheck(t *testing.T) {
	const page = "\n<!DOCTYPE html><title>Verifying your browser</title>"
	for _, c := range []struct {
		status int
		answer string
		left   int
	}{
		{200, page, 1}, {403, page, 1},
		{200, `{"status":"ok"}`, 0}, {200, "", 0}, {403, `{"error":"no"}`, 0}, {400, `{"error":"bad listen"}`, 0},
	} {
		s := followServer(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.answer)
		}))
		s.Cfg.RelayURL, s.Cfg.RelayToken = srv.URL, "x"
		left := func() (n int) {
			s.St.DB.QueryRow(`SELECT count(*) FROM relay_queue`).Scan(&n)
			return n
		}
		s.enqueueRelay([]byte(`{}`), false)
		if s.relayOnce(); left() != c.left {
			t.Errorf("status %d with %q: %d left in the queue, want %d", c.status, c.answer, left(), c.left)
		}
		if c.left == 1 { // the bot check is over: the same listen is still delivered
			c.status, c.answer = 200, `{"status":"ok"}`
			s.St.DB.Exec(`UPDATE relay_queue SET next_try=0`)
			if s.relayOnce(); left() != 0 {
				t.Error("a delivered listen stayed queued")
			}
		}
		srv.Close()
	}
}

func TestFollowConnectChecksTheName(t *testing.T) {
	s := followServer(t)
	fakeLB(t, nil, nil)
	post := func(body string) (int, string) {
		rr := httptest.NewRecorder()
		s.setFollow(lbFollow)(rr, httptest.NewRequest("POST", "/api/v1/follow/listenbrainz", strings.NewReader(body)))
		s.Wait()
		return rr.Code, rr.Body.String()
	}
	if code, body := post(`{"user":"someone-else"}`); code != 400 || !strings.Contains(body, "no ListenBrainz user") {
		t.Errorf("unknown user: %d %s", code, body)
	}
	if code, _ := post(`{"user":"a/b"}`); code != 400 {
		t.Errorf("a name with a slash was accepted: %d", code)
	}
	if code, body := post(`{"user":" listener "}`); code != 200 || s.St.Setting(lbFollow.k("user"), "") != "listener" {
		t.Errorf("connect: %d %s", code, body)
	}
	if since, _ := strconv.ParseInt(s.St.Setting(lbFollow.k("since"), ""), 10, 64); since == 0 {
		t.Error("without history it must start from now, not from the beginning")
	}
	s.St.SetSetting(lbFollow.k("since"), "123")
	if post(`{"user":"listener"}`); s.St.Setting(lbFollow.k("since"), "") != "123" {
		t.Error("reconnecting the same name must carry on where it was")
	}
	if post(`{"user":"listener","history":true,"from":1700000000}`); s.St.Setting(lbFollow.k("since"), "") != "1700000000" || s.St.Setting(lbFollow.k("floor"), "") != "1700000000" {
		t.Error("history from a date must start at that date")
	}
	if post(`{"user":"listener","history":true}`); s.St.Setting(lbFollow.k("floor"), "") != "0" {
		t.Error("history without a date must fetch everything")
	}
}

// A listen that reaches ListenBrainz late, with the time it was played, is still picked up; one from before
// connecting is not.
func TestFollowPicksUpLateListens(t *testing.T) {
	s := followServer(t)
	now := time.Now().Unix()
	listens := []map[string]any{lbListen(now-600, "Artist", "On time", nil)}
	fakeLB(t, listens, nil)
	floor := strconv.FormatInt(now-3600, 10)
	s.St.SetSetting(lbFollow.k("user"), "listener")
	s.St.SetSetting(lbFollow.k("since"), floor)
	s.St.SetSetting(lbFollow.k("floor"), floor)
	s.followOnce(context.Background(), lbFollow)
	// arrives after the first run: played 30 minutes ago (late), and one from before connecting
	listens = append(listens, lbListen(now-1800, "Artist", "Late", nil), lbListen(now-7200, "Artist", "Before", nil))
	fakeLB(t, listens, nil)
	s.followOnce(context.Background(), lbFollow)
	var tracks []string
	rows, _ := s.St.DB.Query(`SELECT t.title FROM listens l JOIN tracks t ON t.id=l.track_id ORDER BY l.ts`)
	for rows.Next() {
		var x string
		rows.Scan(&x)
		tracks = append(tracks, x)
	}
	rows.Close()
	if strings.Join(tracks, ",") != "Late,On time" {
		t.Errorf("stored %v, want the late listen and nothing from before connecting", tracks)
	}
}

// fakeFM serves scrobbles like Last.fm: newest first, in pages, with the playing track on top of page 1
// and a single track as an object instead of a list.
func fakeFM(t *testing.T, scrobbles []int64, playing bool, errCode int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errCode != 0 {
			fmt.Fprintf(w, `{"error":%d,"message":"x"}`, errCode)
			return
		}
		if q.Get("api_key") != strings.Repeat("a", 32) || q.Get("user") != "listener" {
			fmt.Fprint(w, `{"error":10,"message":"Invalid API key"}`)
			return
		}
		from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
		page, _ := strconv.Atoi(q.Get("page"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		var all []map[string]any
		for i := len(scrobbles) - 1; i >= 0; i-- {
			if ts := scrobbles[i]; ts > from {
				all = append(all, map[string]any{"artist": map[string]string{"#text": "Artist", "mbid": ""}, "album": map[string]string{"#text": "Album", "mbid": ""},
					"name": fmt.Sprintf("Track %d", ts), "mbid": "", "date": map[string]string{"uts": strconv.FormatInt(ts, 10)}})
			}
		}
		pages := max((len(all)+limit-1)/limit, 1)
		lo, hi := min((page-1)*limit, len(all)), min(page*limit, len(all))
		var tracks any = all[lo:hi]
		if page == 1 && playing {
			tracks = append([]map[string]any{{"artist": map[string]string{"#text": "Artist"}, "album": map[string]string{"#text": ""}, "name": "Playing now", "@attr": map[string]string{"nowplaying": "true"}}}, all[lo:hi]...)
		}
		if hi-lo == 1 && !(page == 1 && playing) {
			tracks = all[lo]
		}
		json.NewEncoder(w).Encode(map[string]any{"recenttracks": map[string]any{"track": tracks, "@attr": map[string]string{"page": strconv.Itoa(page), "totalPages": strconv.Itoa(pages)}}})
	}))
	t.Cleanup(srv.Close)
	old := fmAPI
	fmAPI = srv.URL + "/"
	t.Cleanup(func() { fmAPI = old })
}

func TestFollowLastfmHistory(t *testing.T) {
	s := followServer(t)
	var scrobbles []int64
	for i := range 2*fmPage + 1 { // three pages, the last holding one track as an object
		scrobbles = append(scrobbles, 1_700_000_000+int64(i)*600)
	}
	fakeFM(t, scrobbles, true, 0)
	s.St.SetSetting(fmFollow.k("user"), "listener")
	s.St.SetSetting(fmFollow.k("key"), strings.Repeat("a", 32))
	s.followOnce(context.Background(), fmFollow)
	var n, lastfm int
	s.St.DB.QueryRow(`SELECT count(*), sum(client='Last.fm') FROM listens`).Scan(&n, &lastfm)
	if n != len(scrobbles) || lastfm != n {
		t.Fatalf("stored %d listens (%d as Last.fm), want %d: every scrobble, not the one playing now", n, lastfm, len(scrobbles))
	}
	if since := s.St.Setting(fmFollow.k("since"), ""); since != strconv.FormatInt(scrobbles[len(scrobbles)-1], 10) {
		t.Errorf("since = %s, want the newest scrobble", since)
	}
}

func TestFollowLastfmConnect(t *testing.T) {
	s := followServer(t)
	fakeFM(t, []int64{1_700_000_000}, false, 0)
	post := func(body string) (int, string) {
		rr := httptest.NewRecorder()
		s.setFollow(fmFollow)(rr, httptest.NewRequest("POST", "/api/v1/follow/lastfm", strings.NewReader(body)))
		s.Wait()
		return rr.Code, rr.Body.String()
	}
	if code, body := post(`{"user":"listener"}`); code != 400 || !strings.Contains(body, "Enter a Last.fm API key") {
		t.Errorf("no key: %d %s", code, body)
	}
	if code, body := post(`{"user":"listener","apiKey":"not-a-key"}`); code != 400 || !strings.Contains(body, "32 letters") {
		t.Errorf("malformed key: %d %s", code, body)
	}
	if code, body := post(`{"user":"listener","apiKey":"` + strings.Repeat("b", 32) + `"}`); code != 400 || !strings.Contains(body, "Last.fm Pro") {
		t.Errorf("refused key: %d %s", code, body)
	}
	if code, body := post(`{"user":"listener","apiKey":"` + strings.Repeat("a", 32) + `"}`); code != 200 {
		t.Fatalf("connect: %d %s", code, body)
	}
	rr := httptest.NewRecorder()
	s.getFollow(fmFollow)(rr, httptest.NewRequest("GET", "/api/v1/follow/lastfm", nil))
	if b := rr.Body.String(); strings.Contains(b, strings.Repeat("a", 32)) || !strings.Contains(b, `"hasKey":true`) {
		t.Errorf("the key must stay on the server: %s", b)
	}
	// the server's key is enough when the user has none
	s.St.DeleteSetting(fmFollow.k("key"))
	s.Cfg.LastfmKey = strings.Repeat("a", 32)
	if code, body := post(`{"user":"listener"}`); code != 200 {
		t.Errorf("with the server's key: %d %s", code, body)
	}
}

func TestFollowLastfmErrors(t *testing.T) {
	s := followServer(t)
	for code, want := range map[int]string{6: "no Last.fm user", 17: "Hide recent listening", 26: "Last.fm Pro"} {
		fakeFM(t, nil, false, code)
		if err := fmCheck(s, context.Background(), "listener", strings.Repeat("a", 32)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %d: %v, want %q", code, err, want)
		}
	}
}
