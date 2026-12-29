package server

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// library is a music server at home, Navidrome and Jellyfin in one.
type library struct {
	songs  []string // "artist|title|album"; the number in this list is the id
	loved  map[string]bool
	refuse bool // the login no longer works
	writes int
	asked  int
}

func libID(i int) string { return fmt.Sprintf("%032d", i) }

func (l *library) unlove(song string) { l.set(song, false) }
func (l *library) love(song string)   { l.set(song, true) }
func (l *library) set(song string, on bool) {
	for _, x := range l.songs {
		if x == song || strings.HasPrefix(x, song+"|") {
			l.loved[x] = on
		}
	}
}

func (l *library) list() string {
	var out []string
	for x, on := range l.loved {
		if on {
			out = append(out, x)
		}
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func (l *library) serve(w http.ResponseWriter, r *http.Request) {
	l.asked++
	q, nav := r.URL.Query(), strings.HasPrefix(r.URL.Path, "/rest/")
	login := r.URL.Path == "/Users/AuthenticateByName"
	if !nav && (l.refuse || !login && !strings.Contains(r.Header.Get("Authorization"), `Token="`+strings.Repeat("7", 32)+`"`)) {
		w.WriteHeader(401)
		return
	}
	if nav && l.refuse {
		w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40}}}`))
		return
	}
	mark := func(id string, on bool) {
		l.writes++
		for i, x := range l.songs {
			if libID(i) == id {
				l.loved[x] = on
			}
		}
	}
	rows := func(want func(x, title string) bool) []any {
		out := []any{}
		for i, x := range l.songs {
			p := strings.Split(x, "|")
			if !want(x, p[1]) {
				continue
			}
			row := map[string]any{"id": libID(i), "title": p[1], "artist": p[0], "artists": []any{map[string]any{"name": p[0]}}}
			if !nav {
				row = map[string]any{"Id": libID(i), "Name": p[1], "Artists": []string{p[0]}, "UserData": map[string]any{"IsFavorite": l.loved[x]}}
			} else if l.loved[x] {
				row["starred"] = "2026-12-01T10:00:00Z"
			}
			out = append(out, row)
		}
		return out
	}
	isLoved := func(x, _ string) bool { return l.loved[x] }
	answer := map[string]any{"status": "ok"}
	switch p := r.URL.Path; {
	case login:
		json.NewEncoder(w).Encode(map[string]any{"AccessToken": strings.Repeat("7", 32), "User": map[string]any{"Id": strings.Repeat("8", 32), "Name": "Demo"}})
		return
	case p == "/Items":
		want := isLoved
		if t := q.Get("searchTerm"); t != "" {
			want = func(_, title string) bool { return strings.Contains(strings.ToLower(title), strings.ToLower(t)) }
		}
		found := rows(want)
		json.NewEncoder(w).Encode(map[string]any{"Items": found, "TotalRecordCount": len(found)})
		return
	case strings.HasPrefix(p, "/UserFavoriteItems/"):
		mark(strings.TrimPrefix(p, "/UserFavoriteItems/"), r.Method == "POST")
		return
	case p == "/rest/getStarred2":
		answer["starred2"] = map[string]any{"song": rows(isLoved)}
	case p == "/rest/search3":
		answer["searchResult3"] = map[string]any{"song": rows(func(_, title string) bool { return strings.Contains(q.Get("query"), title) })}
	case p == "/rest/star", p == "/rest/unstar":
		for _, id := range q["id"] {
			mark(id, p == "/rest/star")
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"subsonic-response": answer})
}

func (l *library) connect(t *testing.T, s *Server, service, user string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(l.serve))
	t.Cleanup(srv.Close)
	s.Cfg.AllowLocalNavidrome = true
	if service == "navidrome" {
		sum := md5.Sum([]byte("pwsalt"))
		if err := s.saveNavSettings(navSettings{base: srv.URL, user: user, token: hex.EncodeToString(sum[:]), salt: "salt"}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if code, body := press(s.setJellyfin, 0, fmt.Sprintf(`{"url":%q,"user":%q,"password":"pw"}`, srv.URL+"/", user)); code != 200 {
		t.Fatalf("connecting: %d %s", code, body)
	}
	s.Wait()
}

func newLibrary(songs ...string) *library { return &library{songs: songs, loved: map[string]bool{}} }

func choose(t *testing.T, s *Server, service, what string, on bool) {
	t.Helper()
	if code, body := press(s.chooseHearts, 0, fmt.Sprintf(`{"service":%q,%q:%v}`, service, what, on)); code != 200 {
		t.Fatalf("%s %s: %d %s", service, what, code, body)
	}
	s.Wait()
}

func each(t *testing.T, test func(t *testing.T, service string)) {
	for _, x := range ownServers {
		t.Run(x, func(t *testing.T) { test(t, x) })
	}
}

func TestLibraryHeartsComeIn(t *testing.T) {
	each(t, func(t *testing.T, service string) {
		s, l := followServer(t), newLibrary("A|One|X", "A|Two|X", "B feat. C|Three|Y", "||")
		l.connect(t, s, service, "demo")
		l.love("A|One")
		l.love("|") // a file without tags
		s.syncLoved(context.Background())
		if got := hearts(t, s); got != "" {
			t.Fatalf("fetched without being asked to: %s", got)
		}
		choose(t, s, service, "fetch", true)
		if got := hearts(t, s); got != "A|One" {
			t.Fatalf("fetched: %s", got)
		}
		l.love("B feat. C|Three")
		l.unlove("A|One")
		s.syncLoved(context.Background())
		if got := hearts(t, s); got != "B|Three" {
			t.Errorf("after a change there: %s", got)
		}
		l.unlove("B feat. C|Three") // also the very last one
		s.syncLoved(context.Background())
		if got := hearts(t, s); got != "" {
			t.Errorf("the last one stayed: %s", got)
		}
		if l.writes > 0 {
			t.Error("sent something without being asked to")
		}
	})
}

func TestLibraryHeartsGoOut(t *testing.T) {
	each(t, func(t *testing.T, service string) {
		s, l := followServer(t), newLibrary("Other|One|Z", "A|One|X", "A|One|Best of", "A|One more|X")
		id, gone := play(t, s, "A", "One", "X", 100), play(t, s, "A", "Not there", "X", 200)
		l.connect(t, s, service, "demo")
		press(s.setLoved, id, `{"love":true}`)
		press(s.setLoved, gone, `{"love":true}`)
		s.Wait()
		if got := l.list(); got != "" {
			t.Fatalf("sent without being asked to: %s", got)
		}
		choose(t, s, service, "send", true)
		if got := l.list(); got != "A|One|X" {
			t.Fatalf("sent: %s", got)
		}
		writes, asked := l.writes, l.asked
		s.syncLoved(context.Background())
		if l.writes != writes || l.asked != asked {
			t.Error("a song that is not in the library is looked for again and again")
		}
		if e := s.St.Setting("loved_"+service+"_status", ""); e != "" {
			t.Errorf("error: %s", e)
		}
		l.love("A|One") // both albums
		press(s.setLoved, id, `{"love":false}`)
		s.Wait()
		if got := l.list(); got != "" {
			t.Errorf("unloved here, still there: %s", got)
		}
		if got := hearts(t, s); got != "A|Not there" {
			t.Errorf("here: %s", got)
		}
	})
}

// A heart from one service reaches the others, and so does taking it away.
func TestHeartsTravelOn(t *testing.T) {
	each(t, func(t *testing.T, service string) {
		f := &lovedFM{}
		s := f.start(t)
		s.St.SetSetting(fmSecret, strings.Repeat("5", 32))
		s.St.SetSetting(fmSession, "session")
		l := newLibrary("A|One|X", "A|Two|X")
		l.connect(t, s, service, "demo")
		choose(t, s, service, "fetch", true)
		choose(t, s, service, "send", true)
		f.love(1000, "A|One")
		s.syncLoved(context.Background())
		if got := l.list(); got != "A|One|X" {
			t.Fatalf("from Last.fm: %s", got)
		}
		l.love("A|Two")
		s.syncLoved(context.Background())
		if !slices.Contains(f.songs, "A|Two") {
			t.Fatalf("to Last.fm: %v", f.songs)
		}
		l.unlove("A|Two")
		s.syncLoved(context.Background())
		s.syncLoved(context.Background())
		if got := hearts(t, s); got != "A|One" || slices.Contains(f.songs, "A|Two") || l.list() != "A|One|X" {
			t.Errorf("unloved there: here %s, Last.fm %v, there %s", got, f.songs, l.list())
		}
	})
}

func TestLibraryTroubleKeepsHearts(t *testing.T) {
	each(t, func(t *testing.T, service string) {
		s, l := followServer(t), newLibrary("A|One|X", "A|Two|X")
		for i := range 20 {
			l.songs = append(l.songs, fmt.Sprintf("Many|Song %d.|X", i))
		}
		l.connect(t, s, service, "demo")
		for _, x := range l.songs {
			l.loved[x] = true
		}
		choose(t, s, service, "fetch", true)
		all := hearts(t, s)
		if strings.Count(all, "|") != 22 {
			t.Fatalf("fetched: %s", all)
		}
		same := func(what string) {
			t.Helper()
			s.syncLoved(context.Background())
			if got := hearts(t, s); got != all {
				t.Errorf("%s took hearts away: %s", what, got)
			}
		}
		l.refuse = true
		same("a refused login")
		if e := s.St.Setting("loved_"+service+"_status", ""); !strings.Contains(e, "login") {
			t.Errorf("error: %q", e)
		}
		l.refuse = false
		l.songs = l.songs[1:]
		delete(l.loved, "A|One|X")
		same("a song removed from the library")
		clear(l.loved)
		same("a library that started over")
		other := newLibrary("A|Two|X", "C|New|Z")
		other.connect(t, s, service, "other")
		same("another server")
		if e := s.St.Setting("loved_"+service+"_status", ""); e != "" {
			t.Errorf("error stays: %q", e)
		}
	})
}

func TestJellyfinKeepsNoPassword(t *testing.T) {
	s, l := followServer(t), newLibrary()
	l.connect(t, s, "jellyfin", "demo")
	var n int
	if s.St.DB.QueryRow(`SELECT count(*) FROM settings WHERE v='pw'`).Scan(&n); n > 0 {
		t.Error("the password is stored")
	}
	rr := httptest.NewRecorder()
	s.getJellyfin(rr, httptest.NewRequest("GET", "/", nil))
	if b := rr.Body.String(); strings.Contains(b, strings.Repeat("7", 32)) || !strings.Contains(b, `"user":"Demo"`) {
		t.Errorf("settings: %s", b)
	}
	l.refuse = true
	if code, _ := press(s.setJellyfin, 0, `{"url":"`+s.jellyfinSet().base+`","user":"demo","password":"no"}`); code != 400 || s.jellyfinSet().token == "" {
		t.Errorf("a wrong password: %d, or it took the connection away", code)
	}
	for _, bad := range []string{"http://169.254.169.254", "file:///etc/passwd", "http://8.8.8.8", "http://user:pw@localhost"} {
		if code, body := press(s.setJellyfin, 0, `{"url":"`+bad+`","user":"demo","password":"pw"}`); code != 400 || strings.Contains(body, "Navidrome") {
			t.Errorf("%s: %d %s", bad, code, body)
		}
	}
}
