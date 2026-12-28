package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

type nowAnswer struct {
	Now *struct {
		Title, Sub, Client string
		Length             int
	}
	Elapsed *int64
}

// lastfmNow is a Last.fm where one track plays after a scrobble; what it answers can change along the way.
type lastfmNow struct {
	playing, last string
	lastAt        int64
	asked, length int
}

func (f *lastfmNow) start(t *testing.T) *Server {
	t.Helper()
	track := func(name string) string {
		return fmt.Sprintf(`{"artist":{"#text":"Velvet Harbour"},"album":{"#text":"Rooftops"},"name":%q`, name)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.URL.Query().Get("method"), "track.getInfo") {
			f.length++
			fmt.Fprint(w, `{"track":{"duration":"240000"}}`)
			return
		}
		f.asked++
		var list []string
		if f.playing != "" {
			list = append(list, track(f.playing)+`,"@attr":{"nowplaying":"true"}}`)
		}
		if f.last != "" {
			list = append(list, track(f.last)+fmt.Sprintf(`,"date":{"uts":"%d"}}`, f.lastAt))
		}
		fmt.Fprintf(w, `{"recenttracks":{"track":[%s],"@attr":{"totalPages":"1"}}}`, strings.Join(list, ","))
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

func ask(t *testing.T, s *Server) (a nowAnswer) {
	t.Helper()
	w := httptest.NewRecorder()
	s.apiNow(w, httptest.NewRequest("GET", "/api/v1/now", nil))
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// again asks Last.fm once more, as if the wait between two questions was over.
func again(t *testing.T, s *Server) nowAnswer {
	t.Helper()
	s.fmNow.next = time.Time{}
	ask(t, s)
	s.Wait()
	return ask(t, s)
}

func TestLastfmNowShowsTheTrackAndHowFar(t *testing.T) {
	f := &lastfmNow{playing: "Rooftops"}
	s := f.start(t)
	a := again(t, s)
	if a.Now == nil || a.Now.Title != "Rooftops" || a.Now.Sub != "Velvet Harbour" || a.Now.Length != 240 {
		t.Fatalf("got %+v", a.Now)
	}
	if a.Elapsed != nil {
		t.Fatalf("nobody saw it begin, yet it is at %d seconds", *a.Elapsed)
	}
	// halfway Last.fm adds the scrobble, dated at the beginning
	f.last, f.lastAt = "Rooftops", time.Now().Unix()-130
	if a = again(t, s); a.Elapsed == nil || *a.Elapsed < 130 || *a.Elapsed > 132 {
		t.Fatalf("elapsed %v, want 130", a.Elapsed)
	}
	// the next track comes up while somebody watches: it began just now
	f.playing = "After the Rain"
	if a = again(t, s); a.Now == nil || a.Now.Title != "After the Rain" || a.Elapsed == nil || *a.Elapsed > 2 {
		t.Fatalf("got %+v, elapsed %v", a.Now, a.Elapsed)
	}
	if a = again(t, s); f.length != 2 {
		t.Fatalf("asked for a length %d times, want once per track", f.length)
	}
	f.playing = ""
	if a = again(t, s); a.Now != nil {
		t.Fatalf("still shows %+v after it stopped", a.Now)
	}
}

func TestLastfmNowStartsWhereTheLastTrackEnded(t *testing.T) {
	f := &lastfmNow{playing: "Slow Light", last: "Rooftops", lastAt: time.Now().Unix() - 300}
	s := f.start(t)
	if _, err := s.St.AddListenNear(store.Listen{Artists: []string{"Velvet Harbour"}, Track: "Rooftops", Album: "Rooftops", Duration: 240, TS: f.lastAt, Client: "Last.fm"}, 300); err != nil {
		t.Fatal(err)
	}
	if a := again(t, s); a.Elapsed == nil || *a.Elapsed < 60 || *a.Elapsed > 62 {
		t.Fatalf("elapsed %v, want 60", a.Elapsed)
	}
}

// Plex dates a scrobble at the moment it sends it, halfway, instead of at the beginning.
func TestLastfmNowUnderstandsScrobblesDatedHalfway(t *testing.T) {
	f := &lastfmNow{playing: "Rooftops"}
	s := f.start(t)
	again(t, s)
	f.last, f.lastAt = "Rooftops", time.Now().Unix()-5
	if a := again(t, s); a.Elapsed == nil || *a.Elapsed < 125 || *a.Elapsed > 127 {
		t.Fatalf("elapsed %v, want 125", a.Elapsed)
	}
	// the next one is opened late: the track before it was over 60 seconds ago
	f.playing, f.lastAt = "Slow Light", time.Now().Unix()-180
	s.fmNow.seen = time.Time{}
	if a := again(t, s); a.Elapsed == nil || *a.Elapsed < 60 || *a.Elapsed > 62 {
		t.Fatalf("elapsed %v, want 60", a.Elapsed)
	}
}

func TestLastfmNowKeepsQuiet(t *testing.T) {
	f := &lastfmNow{playing: "Rooftops"}
	s := f.start(t)
	for range 5 { // a page asks every three seconds, Last.fm is asked far less
		ask(t, s)
	}
	s.Wait()
	if f.asked != 1 {
		t.Fatalf("asked Last.fm %d times", f.asked)
	}
	// a player that reports here itself wins, and its track gets the length it told
	if err := s.St.AddUnplayed(store.Listen{Artists: []string{"Paper Lanterns"}, Track: "Outlines"}); err != nil {
		t.Fatal(err)
	}
	s.nowPlaying(store.Listen{Artists: []string{"Paper Lanterns"}, Track: "Outlines", Client: "Navidrome", Duration: 200})
	if a := again(t, s); a.Now == nil || a.Now.Title != "Outlines" || a.Now.Client != "Navidrome" || a.Now.Length != 200 || a.Elapsed == nil {
		t.Fatalf("got %+v", a.Now)
	}
	_ = s.St.ClearNow("Navidrome")
	again(t, s)
	w := httptest.NewRecorder()
	s.setFMNow(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"on":false}`)))
	was := f.asked
	if a := again(t, s); w.Code != 200 || a.Now != nil || f.asked != was {
		t.Fatalf("switched off (%d), but shows %+v and asked %d times more", w.Code, a.Now, f.asked-was)
	}
	s.askLastfmNow(context.Background()) // one that was on its way when it was switched off
	if a := ask(t, s); a.Now != nil {
		t.Fatalf("shows %+v after switching off", a.Now)
	}
}
