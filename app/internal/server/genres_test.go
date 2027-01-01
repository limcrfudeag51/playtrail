package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func TestGenresFromLastfm(t *testing.T) {
	old := genrePause
	genrePause = 0
	t.Cleanup(func() { genrePause = old })
	asked := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("artist"))
		switch q.Get("artist") {
		case "Aster Vale":
			fmt.Fprint(w, `{"toptags":{"tag":[{"name":"Post-Rock","count":100},{"name":"seen live","count":80},{"name":"Swedish","count":70},{"name":"Aster Vale","count":60},{"name":"post rock","count":50},{"name":"shoegaze","count":"40"},{"name":"jazz","count":3}]}}`)
		case "Oxbow":
			fmt.Fprint(w, `{"toptags":{"tag":{"name":"post rock","count":100}}}`)
		default:
			fmt.Fprint(w, `{"error":6,"message":"The artist you supplied could not be found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	oldAPI := fmAPI
	fmAPI = srv.URL + "/"
	t.Cleanup(func() { fmAPI = oldAPI })

	e := newEnv(t)
	e.login()
	for i, a := range []string{"Aster Vale", "Aster Vale", "Aster Vale", "Oxbow", "Oxbow", "Nobody"} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{a}, Track: "Song", Album: "Album", TS: 1_700_000_000 + int64(i)*600}); err != nil {
			t.Fatal(err)
		}
	}
	e.srv.lookupGenres(context.Background())
	if len(asked) != 0 {
		t.Fatalf("asked for %v while switched off", asked)
	}
	e.st.SetSetting("follow_fm_key", strings.Repeat("a", 32))
	e.st.SetSetting("follow_fm_genres", "1")
	e.srv.lookupGenres(context.Background())
	e.srv.lookupGenres(context.Background())
	if got := strings.Join(asked, ","); got != "Aster Vale,Oxbow,Nobody" {
		t.Fatalf("asked for %s; want every artist once, most played first", got)
	}

	var list struct{ Items []store.Genre }
	json.Unmarshal(e.do("GET", "/api/v1/genres", nil, nil).Body.Bytes(), &list)
	if len(list.Items) != 2 || list.Items[0].Key != "postrock" || list.Items[0].Count != 5 || list.Items[0].Artists != 2 || list.Items[1].Name != "shoegaze" {
		t.Errorf("genres = %+v", list.Items)
	}
	var g store.GenreView
	json.Unmarshal(e.do("GET", "/api/v1/genre/post-rock", nil, nil).Body.Bytes(), &g)
	if g.Count != 5 || len(g.TopArtist) != 2 || len(g.TopAlbum) != 2 || len(g.TopTrack) != 2 || g.TopArtist[0].Title != "Aster Vale" {
		t.Errorf("genre = %+v", g)
	}
	for path, want := range map[string]int{"/api/v1/genre/polka": 404, "/genres": 200, "/genre/postrock": 200, "/genre/": 404} {
		if got := e.do("GET", path, nil, nil).Code; got != want {
			t.Errorf("%s = %d, want %d", path, got, want)
		}
	}

	// another name is another question; a merge takes the genres of the artist it goes into
	id := g.TopArtist[1].ID
	if err := e.st.Rename("artist", id, "Oxbow Lake"); err != nil {
		t.Fatal(err)
	}
	e.srv.lookupGenres(context.Background())
	if asked[len(asked)-1] != "Oxbow Lake" {
		t.Errorf("a renamed artist was not looked up again: %v", asked)
	}
	if err := e.st.MergeArtists(id, g.TopArtist[0].ID); err != nil {
		t.Fatal(err)
	}
	if gs, _ := e.st.ArtistGenres(id); len(gs) != 0 {
		t.Errorf("genres of a merged artist stayed: %v", gs)
	}
}

func bodyOf(v any) *bytes.Reader { b, _ := json.Marshal(v); return bytes.NewReader(b) }

func TestOwnGenres(t *testing.T) {
	hdr := map[string]string{"X-Playtrail": "1"}
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		fmt.Fprint(w, `{"toptags":{"tag":[{"name":"shoegaze","count":100}]}}`)
	}))
	t.Cleanup(srv.Close)
	oldAPI, oldPause := fmAPI, genrePause
	fmAPI, genrePause = srv.URL+"/", 0
	t.Cleanup(func() { fmAPI, genrePause = oldAPI, oldPause })

	e := newEnv(t)
	e.login()
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Aster Vale"}, Track: "Song", Album: "Album", TS: 1_700_000_000}); err != nil {
		t.Fatal(err)
	}
	var id int64
	e.st.DB.QueryRow(`SELECT id FROM artists`).Scan(&id)
	path := fmt.Sprintf("/api/v1/artists/%d/genres", id)
	names := func() string {
		out := []string{}
		gs, _ := e.st.ArtistGenres(id)
		for _, g := range gs {
			out = append(out, g.Name)
		}
		return strings.Join(out, ",")
	}
	if rr := e.do("POST", path, bodyOf(map[string]any{"names": []string{" Post-Rock ", "seen live", "post rock", "Ambient"}}), hdr); rr.Code != 200 {
		t.Fatalf("save = %d %s", rr.Code, rr.Body)
	}
	const want = "post-rock,seen live,ambient" // in the order given, one of each, and nothing filtered out
	if got := names(); got != want {
		t.Fatalf("genres = %s, want %s", got, want)
	}
	e.st.SetSetting("follow_fm_key", strings.Repeat("a", 32))
	e.st.SetSetting("follow_fm_genres", "1")
	if err := e.st.Rename("artist", id, "Aster Vale Trio"); err != nil {
		t.Fatal(err)
	}
	e.srv.lookupGenres(context.Background())
	e.st.SetGenres(id, "Aster Vale Trio", 1, nil) // a lookup that was already on its way
	if got := names(); got != want || asked != 0 {
		t.Errorf("own genres became %s after %d lookups", got, asked)
	}
	var a struct{ GenresOwn bool }
	json.Unmarshal(e.do("GET", fmt.Sprintf("/api/v1/artist/%d", id), nil, nil).Body.Bytes(), &a)
	if !a.GenresOwn {
		t.Error("the page does not know that the genres are your own")
	}
	if rr := e.do("POST", path, bodyOf(map[string]any{"names": nil}), hdr); rr.Code != 200 {
		t.Fatalf("back to Last.fm = %d %s", rr.Code, rr.Body)
	}
	e.srv.jobs.Wait()
	if got := names(); got != "shoegaze" {
		t.Errorf("back to Last.fm: %s", got)
	}
	for body, code := range map[string]int{strings.Repeat("x", 41): 400, "!!": 400} {
		if rr := e.do("POST", path, bodyOf(map[string]any{"names": []string{body}}), hdr); rr.Code != code {
			t.Errorf("genre %q = %d, want %d", body, rr.Code, code)
		}
	}
	if rr := e.do("POST", "/api/v1/artists/999/genres", bodyOf(map[string]any{"names": []string{"jazz"}}), hdr); rr.Code != 404 {
		t.Errorf("unknown artist = %d", rr.Code)
	}
}
