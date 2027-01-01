package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"playtrail/internal/store"
)

// lovedFM is a Last.fm that keeps loved songs.
type lovedFM struct {
	songs  []string // "artist|title", newest first
	at     map[string]int64
	fail   int // error code for track.love and track.unlove
	reads  int // whole lists read
	pages  int // pages of songs read, of any size
	writes []string
}

func (f *lovedFM) love(at int64, songs ...string) {
	for _, x := range songs {
		f.songs, f.at[x] = append([]string{x}, f.songs...), at
	}
}

func (f *lovedFM) unlove(x string) {
	f.songs = slices.DeleteFunc(f.songs, func(y string) bool { return y == x })
}

func (f *lovedFM) start(t *testing.T) *Server {
	t.Helper()
	f.at = map[string]int64{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method == http.MethodPost {
			r.ParseForm()
			q = r.PostForm
			signed := url.Values{}
			for k := range q {
				if k != "api_sig" && k != "format" {
					signed.Set(k, q.Get(k))
				}
			}
			if q.Get("api_sig") != fmSignature(signed, strings.Repeat("5", 32)) {
				json.NewEncoder(w).Encode(map[string]any{"error": 13})
				return
			}
		}
		song := q.Get("artist") + "|" + q.Get("track")
		switch m := q.Get("method"); m {
		case "auth.getToken":
			json.NewEncoder(w).Encode(map[string]any{"token": strings.Repeat("n", 32)})
		case "auth.getSession":
			if q.Get("token") == strings.Repeat("n", 32) { // nobody allowed this one
				w.WriteHeader(403)
				json.NewEncoder(w).Encode(map[string]any{"error": 14})
				return
			}
			name := map[string]string{strings.Repeat("t", 32): "Listener", strings.Repeat("o", 32): "somebody"}[q.Get("token")]
			json.NewEncoder(w).Encode(map[string]any{"session": map[string]any{"name": name, "key": "session"}})
		case "track.love", "track.unlove":
			if f.fail != 0 {
				w.WriteHeader(403)
				json.NewEncoder(w).Encode(map[string]any{"error": f.fail})
				return
			}
			f.writes = append(f.writes, strings.TrimPrefix(m, "track.")+" "+song)
			f.unlove(song)
			if m == "track.love" {
				f.love(4_000_000_000, song)
			}
			w.Write([]byte("{}"))
		case "user.getlovedtracks":
			page, _ := strconv.Atoi(q.Get("page"))
			limit, _ := strconv.Atoi(q.Get("limit"))
			if limit > 1 {
				f.pages++
			}
			if limit > 1 && page*limit >= len(f.songs) {
				f.reads++
			}
			tracks := []any{}
			for _, x := range f.songs[min((page-1)*limit, len(f.songs)):min(page*limit, len(f.songs))] {
				a, title, _ := strings.Cut(x, "|")
				tracks = append(tracks, map[string]any{"name": title, "artist": map[string]any{"name": a}, "date": map[string]any{"uts": strconv.FormatInt(f.at[x], 10)}})
			}
			var list any = tracks
			if len(tracks) == 1 {
				list = tracks[0]
			}
			json.NewEncoder(w).Encode(map[string]any{"lovedtracks": map[string]any{"track": list, "@attr": map[string]any{"total": strconv.Itoa(len(f.songs))}}})
		}
	}))
	t.Cleanup(srv.Close)
	old := fmAPI
	fmAPI = srv.URL + "/"
	t.Cleanup(func() { fmAPI = old })
	s := followServer(t)
	s.St.SetSetting(fmFollow.k("user"), "listener")
	s.St.SetSetting(fmFollow.k("key"), strings.Repeat("a", 32))
	return s
}

func play(t *testing.T, s *Server, artist, title, album string, ts int64) int64 {
	t.Helper()
	_, id, err := s.St.AddListen(store.Listen{Artists: []string{artist}, Track: title, Album: album, TS: ts})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// hearts lists the loved songs as "artist|title", in alphabetical order.
func hearts(t *testing.T, s *Server) string {
	t.Helper()
	items, err := s.St.LovedList("", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range items {
		out = append(out, it.Sub+"|"+it.Title)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func press(h http.HandlerFunc, id int64, body string) (int, string) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.SetPathValue("id", strconv.FormatInt(id, 10))
	rr := httptest.NewRecorder()
	h(rr, r)
	return rr.Code, rr.Body.String()
}

func TestLovedComesFromLastfm(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	one := play(t, s, "Paper Harbour", "Rooftops", "Tides", 100)
	play(t, s, "Paper Harbour", "Rooftops", "Best of", 200) // the same song on another album
	play(t, s, "Paper Harbour", "Low Water", "Tides", 300)
	f.love(1000, "paper harbour|ROOFTOPS", "Nobody|Unheard")
	ctx := context.Background()
	s.syncLoved(ctx)
	if got := hearts(t, s); got != "Nobody|Unheard, Paper Harbour|Rooftops" {
		t.Fatalf("loved: %s", got)
	}
	plays, _ := s.St.Recent(10, 0, 0)
	if !plays[1].Loved || !plays[2].Loved || plays[0].Loved {
		t.Errorf("recently played shows the wrong hearts: %+v", plays)
	}
	if top, _ := s.St.Top("track", 0, 10, 0); !slices.ContainsFunc(top, func(i store.Item) bool { return i.ID == one && i.Loved }) {
		t.Errorf("no heart in the top tracks: %+v", top)
	}
	s.syncLoved(ctx)
	if f.reads != 1 {
		t.Errorf("the whole list was read %d times, nothing had changed", f.reads)
	}
	// played for the first time after it was loved
	play(t, s, "Nobody", "Unheard", "Found", 400)
	if plays, _ = s.St.Recent(1, 0, 0); !plays[0].Loved {
		t.Error("a song loved before it was played has no heart")
	}
	f.unlove("Nobody|Unheard")
	s.syncLoved(ctx)
	if got := hearts(t, s); got != "Paper Harbour|Rooftops" {
		t.Errorf("after unloving on Last.fm: %s", got)
	}
	f.unlove("paper harbour|ROOFTOPS")
	s.syncLoved(ctx)
	if got := hearts(t, s); got != "Paper Harbour|Rooftops" {
		t.Errorf("an empty answer took the hearts away: %s", got)
	}
}

func TestLovedGoesToLastfm(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	a, b := play(t, s, "Paper Harbour", "Rooftops", "Tides", 100), play(t, s, "Paper Harbour", "Low Water", "Tides", 200)
	f.love(1000, "Paper Harbour|Rooftops", "Other|Song")
	ctx := context.Background()
	s.syncLoved(ctx)

	// without permission a change stays here, and what Last.fm says does not undo it
	press(s.setLoved, a, `{"love":false}`)
	press(s.setLoved, b, `{"love":true}`)
	s.Wait()
	f.love(1001, "Other|Newer")
	s.syncLoved(ctx)
	if got := hearts(t, s); got != "Other|Newer, Other|Song, Paper Harbour|Low Water" || len(f.writes) > 0 {
		t.Fatalf("loved: %s, sent %v", got, f.writes)
	}

	if code, body := press(s.askToLove, 0, `{"secret":"short"}`); code != 400 {
		t.Errorf("malformed secret: %d %s", code, body)
	}
	code, body := press(s.askToLove, 0, `{"secret":"`+strings.Repeat("5", 32)+`"}`)
	if code != 200 || !strings.Contains(body, "last.fm/api/auth/?api_key=") {
		t.Fatalf("ask: %d %s", code, body)
	}
	if code, body := press(s.askToLove, 0, `{"secret":"`+strings.Repeat("6", 32)+`"}`); code != 400 || !strings.Contains(body, "another API key") || s.fmSharedSecret() != strings.Repeat("5", 32) {
		t.Fatalf("the secret of another key: %d %s", code, body)
	}
	s.St.SetSetting(fmSecret, strings.Repeat("6", 32)) // saved by an earlier version
	if code, body := press(s.askToLove, 0, `{"secret":""}`); code != 400 || !strings.Contains(body, "another API key") {
		t.Fatalf("a wrong secret that was saved: %d %s", code, body)
	}
	s.St.SetSetting(fmSecret, strings.Repeat("5", 32))
	if code, body := press(s.allowedToLove, 0, `{"token":"`+strings.Repeat("o", 32)+`"}`); code != 400 || !strings.Contains(body, "another Last.fm account") {
		t.Errorf("somebody else's token: %d %s", code, body)
	}
	if code, body := press(s.allowedToLove, 0, `{"token":"`+strings.Repeat("t", 32)+`"}`); code != 200 {
		t.Fatalf("allowed: %d %s", code, body)
	}
	s.Wait()
	slices.Sort(f.writes)
	if got := strings.Join(f.writes, ", "); got != "love Paper Harbour|Low Water, unlove Paper Harbour|Rooftops" {
		t.Fatalf("sent: %s", got)
	}
	f.writes = nil
	s.syncLoved(ctx)
	s.syncLoved(ctx)
	if len(f.writes) > 0 {
		t.Errorf("sent twice: %v", f.writes)
	}
	if got := hearts(t, s); got != "Other|Newer, Other|Song, Paper Harbour|Low Water" {
		t.Errorf("loved after sending: %s", got)
	}
	rr := httptest.NewRecorder()
	s.getFollow(fmFollow)(rr, httptest.NewRequest("GET", "/", nil))
	if b := rr.Body.String(); strings.Contains(b, strings.Repeat("5", 32)) || !strings.Contains(b, `"send":true`) {
		t.Errorf("settings: %s", b)
	}

	// loved again on Last.fm after it was unloved here
	f.love(4_100_000_000, "Paper Harbour|Rooftops")
	s.syncLoved(ctx)
	if got := hearts(t, s); !strings.Contains(got, "Rooftops") {
		t.Errorf("loved again there: %s", got)
	}

	// a busy Last.fm is asked again, a withdrawn permission is not
	f.fail = 29
	press(s.setLoved, a, `{"love":false}`)
	s.Wait()
	f.fail = 0
	s.syncLoved(ctx)
	if len(f.writes) != 1 {
		t.Errorf("after a busy moment: %v", f.writes)
	}
	f.fail = 9
	press(s.setLoved, b, `{"love":false}`)
	s.Wait()
	if s.St.Setting(fmSession, "") != "" || !strings.Contains(s.St.Setting(lovedStatus, ""), "Allow it again") {
		t.Error("a withdrawn permission must show")
	}
}

// Loved here and taken back on Last.fm a moment later, before the next look at the list there.
func TestUnlovedOnLastfmRightAfterSending(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	id := play(t, s, "Paper Harbour", "Low Water", "Tides", 100)
	f.love(1000, "Other|Song")
	s.St.SetSetting(fmSecret, strings.Repeat("5", 32))
	s.St.SetSetting(fmSession, "session")
	s.syncLoved(context.Background())

	press(s.setLoved, id, `{"love":true}`)
	s.Wait()
	if got := hearts(t, s); got != "Other|Song, Paper Harbour|Low Water" || len(f.writes) != 1 {
		t.Fatalf("loved: %s, sent %v", got, f.writes)
	}
	f.unlove("Paper Harbour|Low Water")
	s.syncLoved(context.Background())
	if got := hearts(t, s); got != "Other|Song" {
		t.Errorf("the heart stayed: %s", got)
	}
}

// A long list is only read as far as it takes to explain what changed.
func TestLongLovedListIsReadInPart(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	for i := range 2500 {
		f.love(int64(1000+i), fmt.Sprintf("Artist %d|Song %d", i%40, i))
	}
	f.love(5000, "Artist 1|song 1") // Last.fm has it twice, in another spelling
	check := func(what string, pages int, want int) {
		t.Helper()
		f.pages = 0
		s.syncLoved(context.Background())
		if n, _ := s.St.LovedCount(); n != want || f.pages != pages {
			t.Errorf("%s: %d hearts after %d pages, want %d after %d", what, n, f.pages, want, pages)
		}
	}
	check("first time", 3, 2500)
	check("nothing new", 0, 2500)
	f.love(5001, "Paper Harbour|Low Water", "Paper Harbour|Rooftops")
	check("2 new", 1, 2502)
	f.unlove("Paper Harbour|Low Water")
	check("a recent one gone", 1, 2501)
	f.unlove("Artist 0|Song 2400")
	f.love(5002, "Paper Harbour|Tides")
	check("1 new and 1 gone", 1, 2501)
	f.unlove("Artist 20|Song 2100")
	check("one gone further down", 2, 2500)
	f.unlove("Artist 5|Song 5")
	check("an old one gone", 4, 2499)
	f.unlove("Artist 1|song 1")
	check("one of the 2 spellings gone", 4, 2499)
	for _, gone := range []string{"Artist 0|Song 2400", "Artist 20|Song 2100", "Artist 5|Song 5"} {
		if strings.Contains(hearts(t, s), gone) {
			t.Errorf("%s still has a heart", gone)
		}
	}
}

// An open page asks what plays every few seconds; that also brings in what was loved on Last.fm, without asking it each time.
func TestOpenPageSeesLastfmHearts(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	id := play(t, s, "Paper Harbour", "Low Water", "Tides", 100)
	f.love(1000, "Other|Song")
	ver := func() (v struct{ Hearts int64 }) {
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/now", nil))
		s.Wait()
		json.Unmarshal(rr.Body.Bytes(), &v)
		return
	}
	ver()
	before := ver()
	f.love(1001, "Paper Harbour|Low Water")
	if ver() != before {
		t.Error("asked Last.fm again at once")
	}
	s.heartsNext.Store("lastfm", int64(0)) // some seconds later
	ver()
	if ver() == before {
		t.Error("the page does not hear of the new heart")
	}
	if code, body := press(s.lovedOf, 0, fmt.Sprintf(`{"ids":[%d,999]}`, id)); code != 200 || !strings.Contains(body, fmt.Sprintf(`"loved":[%d]`, id)) {
		t.Errorf("loved of these: %d %s", code, body)
	}
}

func TestLovedSurvivesDisconnect(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	f.love(1000, "A|One", "A|Two")
	s.syncLoved(context.Background())
	s.St.SetSetting(fmSecret, strings.Repeat("5", 32))
	s.St.SetSetting(fmSession, "session")
	s.clearFollow(fmFollow)(httptest.NewRecorder(), httptest.NewRequest("DELETE", "/", nil))
	if got := hearts(t, s); got != "A|One, A|Two" {
		t.Errorf("disconnecting took hearts away: %s", got)
	}
	for _, k := range []string{fmSecret, fmSession, lovedSeen} {
		if s.St.Setting(k, "") != "" {
			t.Errorf("%s stayed behind", k)
		}
	}
}

func TestLovedWithoutLastfm(t *testing.T) {
	s := followServer(t)
	id := play(t, s, "Paper Harbour", "Rooftops", "Tides", 100)
	if code, _ := press(s.setLoved, id, `{"love":true}`); code != 200 || hearts(t, s) != "Paper Harbour|Rooftops" {
		t.Errorf("love: %d, %s", code, hearts(t, s))
	}
	if code, _ := press(s.setLoved, id+99, `{"love":true}`); code != 404 {
		t.Errorf("unknown track: %d", code)
	}
	press(s.setLoved, id, `{"love":false}`)
	var left int
	if s.St.DB.QueryRow(`SELECT count(*) FROM loved`).Scan(&left); left != 0 {
		t.Errorf("%d rows left", left)
	}
	s.Wait()
}

// md5 of api_keyxxxxxxxxxxmethodauth.getSessiontokenyyyyyyilovecher, the way https://www.last.fm/api/webauth describes it
func TestLastfmSignature(t *testing.T) {
	q := url.Values{"token": {"yyyyyy"}, "api_key": {"xxxxxxxxxx"}, "method": {"auth.getSession"}}
	if got := fmSignature(q, "ilovecher"); got != "b87d61da3cda91a8b6746c4aef55d6f8" {
		t.Errorf("signature %s", got)
	}
}

func TestLovedPageOpensByItsAddress(t *testing.T) {
	if rr := newEnv(t).do("GET", "/loved", nil, nil); rr.Code != 200 {
		t.Errorf("/loved: %d", rr.Code)
	}
}

func TestRestoreAsksToSendHeartsAgain(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.st.SetSetting(fmSession, "session")
	e.st.SetSetting(fmSecret, "secret")
	if code := restoreWith(t, e); code != 200 {
		t.Fatal(code)
	}
	if e.st.Setting(fmSession, "") != "" || e.st.Setting(fmSecret, "") != "secret" {
		t.Error("the hearts of a back-up would go to Last.fm")
	}
}

func TestServerKeyStaysWithMainUser(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	h.main.srv.Cfg.LastfmKey = strings.Repeat("a", 32)
	if err := h.open("sam"); err != nil {
		t.Fatal(err)
	}
	s := h.byName("sam")
	s.St.SetSetting(fmFollow.k("user"), "sam")
	if code, body := press(s.askToLove, 0, `{"secret":"`+strings.Repeat("5", 32)+`"}`); code != 409 || strings.Contains(body, "aaaa") {
		t.Errorf("the key of the server goes to an added user: %d %s", code, body)
	}
}

func TestWrongSecretIsForgotten(t *testing.T) {
	f := &lovedFM{}
	s := f.start(t)
	s.St.SetSetting(fmSecret, strings.Repeat("6", 32))
	f.fail = 13
	if code, body := press(s.askToLove, 0, `{}`); code != 400 || s.St.Setting(fmSecret, "") != "" {
		t.Errorf("a wrong secret stays: %d %s", code, body)
	}
}
