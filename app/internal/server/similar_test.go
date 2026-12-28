package server

import (
	"encoding/json"
	"fmt"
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

func TestSimilarArtists(t *testing.T) {
	defer func(d time.Duration) { similarPause = d }(similarPause)
	similarPause = 0
	e, _ := onlineEnv(t)
	ids := map[string]int64{}
	for i, a := range []string{"Harbour", "Harbour", "Lantern", "Quiet One"} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{a}, Album: "A", Track: "T", TS: 1_700_000_000 + int64(i)*600}); err != nil {
			t.Fatal(err)
		}
		it, _ := e.st.ArtistByName(a)
		ids[a] = it.ID
	}
	asked := []string{}
	next := roundTrip(func(r *http.Request) (*http.Response, error) {
		q, out := r.URL.Query(), `{"error":6}`
		asked = append(asked, r.URL.Host+" "+q.Get("artist")+q.Get("q"))
		switch {
		case q.Get("method") == "artist.getSimilar" && q.Get("artist") == "Harbour":
			out = `{"similarartists":{"artist":[{"name":"Stranger","match":"0.9"},{"name":"lantern","match":"0.5"},{"name":"Harbour","match":"0.4"}]}}`
		case r.URL.Path == "/search/artist" && q.Get("q") == "Harbour":
			out = `{"data":[{"id":1,"name":"Harbour Choir"},{"id":7,"name":"Harbour"}]}`
		case r.URL.Path == "/artist/7/related":
			out = `{"data":[{"id":8,"name":"Lantern"},{"id":9,"name":"Only Deezer"}]}`
		case strings.HasPrefix(r.URL.Path, "/search"):
			out = `{"data":[]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(out)), Request: r}, nil
	})
	e.srv.HTTP.Transport = egress.Transport{Gate: e.srv, Next: next}
	e.srv.Art.Sources = artwork.Sources(map[string]bool{"deezer": true}, artwork.DefaultEndpoints(), &http.Client{Transport: egress.Transport{Next: next}})

	page := func(artist, query string) (names []string, pending bool) {
		t.Helper()
		rr := e.do("GET", fmt.Sprintf("/api/v1/artist/%d/similar%s", ids[artist], query), nil, nil)
		var out struct {
			Items   []store.Item
			Pending bool
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
			t.Fatalf("%d %s", rr.Code, rr.Body)
		}
		for _, it := range out.Items {
			names = append(names, fmt.Sprintf("%s:%t", it.Title, it.ID > 0))
		}
		return names, out.Pending
	}
	e.srv.lookupSimilar(t.Context())
	if names, pending := page("Harbour", "?wait=1"); len(asked) != 0 || len(names) != 0 || pending {
		t.Fatalf("switched off, but asked %v and shows %v", asked, names)
	}
	e.st.SetSetting(fmFollow.k("user"), "listener")
	e.st.SetSetting(fmFollow.k("key"), strings.Repeat("a", 32))
	e.st.SetSetting(similarSwitch, "1")
	if _, pending := page("Harbour", ""); !pending || len(asked) != 0 {
		t.Fatalf("the page waits for a service: asked %v", asked)
	}
	// Lantern is named by both, so it goes before the best one of Last.fm
	want := []string{"Lantern:true", "Stranger:false", "Only Deezer:false"}
	if names, pending := page("Harbour", "?wait=1"); !slices.Equal(names, want) || !pending {
		t.Fatalf("got %v, want %v, and the pictures still to come", names, want)
	}
	if names, pending := page("Harbour", "?wait=1"); !slices.Equal(names, want) || pending {
		t.Fatalf("after the pictures: %v, pending %t", names, pending)
	}
	was := len(asked)
	if names, pending := page("Harbour", ""); !slices.Equal(names, want) || pending || len(asked) != was {
		t.Errorf("stored: %v, pending %t, asked %v", names, pending, asked[was:])
	}

	e.srv.lookupSimilar(t.Context())
	e.srv.lookupSimilar(t.Context())
	fm := slices.DeleteFunc(slices.Clone(asked), func(x string) bool { return !strings.HasPrefix(x, "ws.audioscrobbler.com") })
	if len(fm) != 3 { // every artist once
		t.Errorf("asked Last.fm %d times: %v", len(fm), fm)
	}
	if names, _ := page("Quiet One", ""); len(names) != 0 {
		t.Errorf("an artist nobody knows: %v", names)
	}
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Stranger"}, Album: "A", Track: "T", TS: 1_700_100_000}); err != nil {
		t.Fatal(err)
	}
	if names, _ := page("Harbour", ""); !slices.Contains(names, "Stranger:true") {
		t.Errorf("an artist you play by now is in the library: %v", names)
	}
	was = len(asked)
	e.srv.lookupSimilar(t.Context())
	if len(asked) == was {
		t.Error("a new artist was not looked up")
	}
	if rr := e.do("GET", "/api/v1/artist/999/similar", nil, nil); rr.Code != 404 {
		t.Errorf("unknown artist = %d", rr.Code)
	}
}
