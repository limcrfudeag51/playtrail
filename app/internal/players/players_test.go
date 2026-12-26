package players

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPlayerFromNowPlaying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Ruby","artist":"Kaiser Chiefs","playerName":"Arpeggi"}]}}}`))
	}))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=x" })
	if got := r.Player(context.Background(), "Kaiser Chiefs", "Ruby!"); got != "Arpeggi" {
		t.Fatalf("got %q", got)
	}
	if got := r.Player(context.Background(), "Someone Else", "Ruby"); got != "" {
		t.Fatalf("other artist should not match, got %q", got)
	}
	if got := New(func() (string, string) { return "", "" }).Player(context.Background(), "Kaiser Chiefs", "Ruby"); got != "" {
		t.Fatalf("not configured must give empty, got %q", got)
	}
}

func TestPlayCountsAfterThreshold(t *testing.T) {
	list := `{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Ruby","artist":"Kaiser Chiefs","album":"Souvenir","duration":200,"username":"demo","playerName":"Arpeggi"}]}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(list)) }))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=demo" })
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	var got []Play
	r.OnPlay = func(p Play) { got = append(got, p) }
	for _, sec := range []int{0, 40, 99, 101, 150} { // 200 s track: threshold 100 s
		clock = time.Unix(1000+int64(sec), 0)
		if _, err := r.poll(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 1 || got[0].Player != "Arpeggi" || got[0].Start.Unix() != 1000 {
		t.Fatalf("got %+v, want one play from the first sighting", got)
	}
	list = `{"subsonic-response":{"nowPlaying":{"entry":[]}}}` // skipped before the threshold elsewhere: nothing counted
	r.poll(context.Background())
	if len(r.act) != 0 {
		t.Fatal("finished track must be forgotten")
	}
}

func TestPausedTrack(t *testing.T) {
	state := "paused"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Monster","artist":"Michael Jackson","duration":200,"state":"` + state + `"}]}}}`))
	}))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=x" })
	r.poll(context.Background())
	if !r.Paused("Michael Jackson, 50 Cent", "Monster") {
		t.Fatal("paused track must be reported as paused")
	}
	state = "playing"
	r.poll(context.Background())
	if r.Paused("Michael Jackson", "Monster") {
		t.Fatal("playing track must not be paused")
	}
}

func TestRepeatCountsAgainAndOtherUsersAreIgnored(t *testing.T) {
	ago := 0
	list := func() string {
		return fmt.Sprintf(`{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Ruby","artist":"Kaiser Chiefs","duration":60,"username":"demo","playerName":"Arpeggi","minutesAgo":%d},{"title":"Ruby","artist":"Kaiser Chiefs","duration":60,"username":"other","state":"paused","playerName":"X"}]}}}`, ago)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(list())) }))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=demo" })
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	var got []Play
	r.OnPlay = func(p Play) { got = append(got, p) }
	step := func(sec int, minutesAgo int) {
		clock, ago = time.Unix(1000+int64(sec), 0), minutesAgo
		r.poll(context.Background())
	}
	step(0, 0)
	step(40, 0) // 60 s track: threshold 30 s
	step(70, 1)
	if len(got) != 1 {
		t.Fatalf("first play: got %d", len(got))
	}
	if r.Paused("Kaiser Chiefs", "Ruby") {
		t.Fatal("another user's pause must not hide my track")
	}
	step(130, 0) // the server says it started again just now: repeat
	step(170, 0)
	if len(got) != 2 {
		t.Fatalf("repeat should count again, got %d plays", len(got))
	}
}

func TestPausedMatchesFeatSpelling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Monster","artist":"Artist A feat. Artist B","duration":200,"state":"paused","playerName":"Arpeggi"}]}}}`))
	}))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=x" })
	r.poll(context.Background())
	if !r.Paused("Artist A, Artist B", "Monster") {
		t.Fatal("'A feat. B' on the server and 'A, B' in the database are the same track")
	}
	if got := r.Player(context.Background(), "Artist A, Artist B", "Monster"); got != "Arpeggi" {
		t.Fatalf("player = %q, want Arpeggi", got)
	}
	if r.Paused("Someone Else", "Monster") {
		t.Fatal("another artist must not match")
	}
}

func TestWatchingOnlyAfterRecentPoll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"subsonic-response":{"nowPlaying":{}}}`))
	}))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=demo" })
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	if r.Watching() {
		t.Fatal("never polled: not watching")
	}
	r.poll(context.Background())
	if !r.Watching() {
		t.Fatal("just polled: watching")
	}
	clock = clock.Add(3 * time.Minute)
	if r.Watching() || (*Resolver)(nil).Watching() {
		t.Fatal("old poll or no resolver: not watching")
	}
}

func TestPlayKeepsTheArtistsApart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"subsonic-response":{"nowPlaying":{"entry":[{"title":"Tune","artist":"North, South","artists":[{"id":"1","name":"North"},{"id":"2","name":"South"}],"duration":60}]}}}`)
	}))
	defer srv.Close()
	r := New(func() (string, string) { return srv.URL, "u=demo" })
	clock := time.Unix(1000, 0)
	r.now = func() time.Time { return clock }
	var got []Play
	r.OnPlay = func(p Play) { got = append(got, p) }
	r.poll(context.Background())
	clock = time.Unix(1040, 0)
	r.poll(context.Background())
	if len(got) != 1 || got[0].Artist != "North, South" || len(got[0].Artists) != 2 || got[0].Artists[1] != "South" {
		t.Fatalf("got %+v, want one play by North and South", got)
	}
}
