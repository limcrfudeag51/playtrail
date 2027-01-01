package server

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/egress"
	"playtrail/internal/store"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewMusic(t *testing.T) {
	defer func(d time.Duration) { newPause = d }(newPause)
	newPause = 0
	e, o := onlineEnv(t)
	e.srv.Art.Sources = artwork.Sources(map[string]bool{"deezer": true}, artwork.DefaultEndpoints(), &http.Client{Transport: egress.Transport{Next: o}})
	for n := range 12 {
		for _, l := range []store.Listen{{Artists: []string{"Harbour"}, Album: "Harbour One", Track: "Song"}, {Artists: []string{"Lantern"}, Album: "Glow", Track: "Wick"}} {
			l.TS = time.Now().Unix() - int64(n*600+len(l.Album))
			if _, _, err := e.st.AddListen(l); err != nil {
				t.Fatal(err)
			}
		}
	}
	asked := 0
	e.srv.HTTP.Transport = egress.Transport{Gate: e.srv, Next: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked++
		q, out := r.URL.Query(), `{"error":6}`
		switch q.Get("method") + " " + q.Get("artist") {
		case "artist.getSimilar Harbour":
			out = `{"similarartists":{"artist":[{"name":"lantern","match":"1"},{"name":"Newcomer","match":"0.9"},{"name":"Second","match":"0.4"},{"name":"Third","match":"0.3"},{"name":"Fifth","match":"0.2"}]}}`
		case "artist.getSimilar Lantern":
			out = `{"similarartists":{"artist":{"name":"Fourth","match":"0.5"}}}`
		case "artist.getTopAlbums Harbour":
			out = `{"topalbums":{"album":[{"name":"Harbour One (Deluxe Edition)","playcount":900},{"name":"Song","playcount":800},{"name":"(null)","playcount":700},{"name":"Harbour Two","playcount":600}]}}`
		case "artist.getTopAlbums Lantern":
			out = `{"topalbums":{"album":[{"name":"Glow","playcount":9000},{"name":"Wrong name","playcount":3}]}}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
	})}
	call := func(method, path, body string) string {
		t.Helper()
		rr := e.do(method, "/api/v1/"+path, strings.NewReader(body), map[string]string{"X-Playtrail": "1"})
		e.srv.Wait()
		return rr.Body.String()
	}

	e.srv.lookupNew(t.Context())
	if asked != 0 {
		t.Fatal("asked Last.fm without being switched on")
	}
	if s := call("POST", "follow/lastfm/new", `{"on":true}`); !strings.Contains(s, "key") {
		t.Fatalf("without a key: %s", s)
	}
	e.st.SetSetting(fmFollow.k("user"), "listener")
	e.st.SetSetting(fmFollow.k("key"), strings.Repeat("a", 32))
	call("POST", "follow/lastfm/new", `{"on":true}`)

	var names []string
	for _, p := range e.srv.loadNew(newSaved).Items {
		names = append(names, p.Artist+"/"+p.Album+"/"+p.Why)
	}
	if want := []string{"Newcomer//Harbour", "Fourth//Lantern", "Second//Harbour", "Third//Harbour", "Fifth//Harbour", "Harbour/Harbour Two/"}; !slices.Equal(names, want) {
		t.Fatalf("got %q, want %q", names, want)
	}
	var page struct {
		Shelves []struct {
			ID    string
			Items []struct{ Title, Why string }
		}
	}
	if s := call("GET", "foryou", ""); json.Unmarshal([]byte(s), &page) != nil || len(page.Shelves) != 1 || page.Shelves[0].ID != "newartists" || len(page.Shelves[0].Items) != 5 {
		t.Fatalf("the page: %s", s)
	}
	if hosts := o.reset(); !slices.Contains(hosts, "api.deezer.com") {
		t.Errorf("no picture was looked for: %v", hosts)
	}

	was := asked
	e.srv.lookupNew(t.Context())
	if asked != was {
		t.Error("asked Last.fm again within the week")
	}
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Newcomer"}, Album: "First", Track: "One", TS: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	if got := e.srv.loadNew(newSaved).Items; len(got) != 5 || got[0].Artist == "Newcomer" {
		t.Errorf("an artist you play by now is not new: %v", got)
	}
	call("POST", "privacy", `{"service":"lastfm","on":false}`)
	if s := call("GET", "foryou", ""); strings.Contains(s, "newartists") {
		t.Errorf("switched off in Privacy: %s", s)
	}
	if call("POST", "privacy", `{"service":"lastfm","on":true}`); !strings.Contains(call("GET", "foryou", ""), "Fourth") {
		t.Error("switched on again, but the list is gone")
	}
	if call("DELETE", "follow/lastfm", ""); strings.Contains(call("GET", "foryou", ""), "Fourth") {
		t.Error("still there after disconnecting")
	}
}

// The pictures of new music belong to no item in the library: they stay as long as they are in the list.
func TestNewMusicPictures(t *testing.T) {
	e, _ := onlineEnv(t)
	image, err := artwork.SaveBytes(e.srv.Art.Dir, tinyPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	save := func(items ...newPick) {
		t.Helper()
		if err := e.srv.saveNew(newSaved, newPicks{1, items}); err != nil {
			t.Fatal(err)
		}
	}
	save(newPick{Artist: "Newcomer", Image: image})
	save(newPick{Artist: "Newcomer"}, newPick{Artist: "Second"})
	if got := e.srv.loadNew(newSaved).Items; got[0].Image != image {
		t.Fatalf("a new list lost the picture: %v", got)
	}
	save(newPick{Artist: "Second"})
	if imageFile(e.dir, image, 1) != "" {
		t.Error("the picture of an artist that is no longer in the list stayed behind")
	}
	save(newPick{Artist: "Second", Image: image})
	if got := e.srv.loadNew(newSaved).Items; got[0].Image != "" {
		t.Error("a picture that is gone after a restore is still shown")
	}
}
