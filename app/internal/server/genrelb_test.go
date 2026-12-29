package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

const (
	oxbowID  = "11111111-1111-4111-8111-111111111111"
	otherID  = "22222222-2222-4222-8222-222222222222" // another artist with the same name
	storedID = "33333333-3333-4333-8333-333333333333"
)

// mbAndLB stands in for MusicBrainz, which knows two artists called Oxbow, and for ListenBrainz.
func mbAndLB(t *testing.T, e *tenv) *[]string {
	t.Helper()
	asked := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("query"); q != "" {
			*asked = append(*asked, "mb "+q)
			if !strings.Contains(q, `artist:"Oxbow"`) {
				fmt.Fprint(w, `{"recordings":[]}`)
				return
			}
			rec := func(title, id, name string) string {
				return fmt.Sprintf(`{"title":%q,"artist-credit":[{"name":%q,"artist":{"id":%q,"name":%q}}]}`, title, name, id, name)
			}
			fmt.Fprintf(w, `{"recordings":[%s,%s,%s,%s]}`, rec("Tide", otherID, "Oxbow"), rec("Tide", oxbowID, "Oxbow"), rec("Lantern", oxbowID, "Oxbow"), rec("Lantern", storedID, "Oxbow Tribute"))
			return
		}
		id := r.URL.Query().Get("artist_mbids")
		*asked = append(*asked, "lb "+id)
		if id == storedID {
			fmt.Fprint(w, `[{"artist_mbid":"x","tag":{"artist":[]}}]`)
			return
		}
		fmt.Fprint(w, `[{"tag":{"artist":[{"tag":"rock","count":1,"genre_mbid":"g"},{"tag":"doom metal","count":4,"genre_mbid":"g"},{"tag":"touring in may","count":30},{"tag":"noise rock","count":20,"genre_mbid":"g"}]}}]`)
	}))
	t.Cleanup(srv.Close)
	oldLB, oldPause := lbAPI, genrePause
	lbAPI, genrePause = srv.URL, 0
	t.Cleanup(func() { lbAPI, genrePause = oldLB, oldPause })
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: filepath.Join(e.dir, "images"), Gate: e.srv, Log: e.srv.Log,
		Sources: artwork.Sources(map[string]bool{"caa": true, "musicbrainz": true}, artwork.Endpoints{MusicBrainz: srv.URL}, srv.Client())}
	return asked
}

func genresOf(t *testing.T, e *tenv, artist string) string {
	t.Helper()
	var id int64
	if err := e.st.DB.QueryRow(`SELECT id FROM artists WHERE name=?`, artist).Scan(&id); err != nil {
		t.Fatal(err)
	}
	gs, err := e.st.ArtistGenres(id)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, g := range gs {
		out = append(out, g.Name)
	}
	return strings.Join(out, ",")
}

func TestGenresFromListenBrainz(t *testing.T) {
	hdr := map[string]string{"X-Playtrail": "1"}
	e := newEnv(t)
	e.login()
	asked := mbAndLB(t, e)
	for i, l := range []store.Listen{{Artists: []string{"Oxbow"}, Track: "Tide (Live)"}, {Artists: []string{"Oxbow"}, Track: "Lantern"}, {Artists: []string{"Oxbow"}, Track: "Lantern"},
		{Artists: []string{"Has Number"}, ArtistMBIDs: []string{storedID}, Track: "Song"}} {
		l.Album, l.TS = "Album", 1_700_000_000+int64(i)*600
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	if rr := e.do("POST", "/api/v1/follow/listenbrainz/genres", bodyOf(map[string]any{"on": true}), hdr); rr.Code != 200 { // without an account there
		t.Fatalf("switching on = %d %s", rr.Code, rr.Body)
	}
	e.srv.jobs.Wait()
	want := `mb (recording:"Lantern" OR recording:"Tide") AND artist:"Oxbow"; lb ` + oxbowID + "; lb " + storedID
	if got := strings.Join(*asked, "; "); got != want {
		t.Errorf("asked\n%s\nwant\n%s", got, want)
	}
	if got := genresOf(t, e, "Oxbow"); got != "noise rock,doom metal" { // most votes first, a tag that is no genre and one with too few votes left out
		t.Errorf("genres = %q", got)
	}
	e.srv.lookupGenres(context.Background())
	if len(*asked) != 3 {
		t.Errorf("asked again: %v", (*asked)[3:])
	}

	// both on: ListenBrainz only fills in what Last.fm does not know
	fm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("artist") == "Has Number" {
			fmt.Fprint(w, `{"toptags":{"tag":[{"name":"shoegaze","count":100}]}}`)
			return
		}
		fmt.Fprint(w, `{"error":6}`)
	}))
	t.Cleanup(fm.Close)
	oldAPI := fmAPI
	fmAPI = fm.URL + "/"
	t.Cleanup(func() { fmAPI = oldAPI })
	e.st.SetSetting("follow_fm_key", strings.Repeat("a", 32))
	if rr := e.do("POST", "/api/v1/follow/lastfm/genres", bodyOf(map[string]any{"on": true}), hdr); rr.Code != 200 {
		t.Fatalf("switching Last.fm on = %d %s", rr.Code, rr.Body)
	}
	e.srv.jobs.Wait()
	if got := genresOf(t, e, "Has Number"); got != "shoegaze" {
		t.Errorf("an artist without genres was not asked for again: %q", got)
	}
	if got := genresOf(t, e, "Oxbow"); got != "noise rock,doom metal" {
		t.Errorf("genres that were there became %q", got)
	}
	if err := e.st.Rename("artist", 1, "Oxbow Lake"); err != nil {
		t.Fatal(err)
	}
	e.srv.lookupGenres(context.Background())
	if last := (*asked)[len(*asked)-1]; !strings.HasPrefix(last, "mb ") || !strings.Contains(last, "Oxbow Lake") {
		t.Errorf("Last.fm knew nothing, then asked %q", last)
	}
}

func TestListenBrainzGenresNeedMusicBrainz(t *testing.T) {
	hdr := map[string]string{"X-Playtrail": "1"}
	e := newEnv(t)
	e.login()
	asked := mbAndLB(t, e)
	on := bodyOf(map[string]any{"on": true})
	set := func() (used bool) {
		var p struct {
			Services []outService `json:"services"`
		}
		json.Unmarshal(e.do("GET", "/api/v1/privacy", nil, nil).Body.Bytes(), &p)
		for _, s := range p.Services {
			used = used || s.ID == "listenbrainz" && s.Set
		}
		return used
	}
	if set() {
		t.Error("ListenBrainz counts as connected before it is used")
	}
	e.st.SetSetting(offOne+"musicbrainz", "1")
	if rr := e.do("POST", "/api/v1/follow/listenbrainz/genres", on, hdr); rr.Code != 409 {
		t.Errorf("without MusicBrainz = %d, want 409", rr.Code)
	}
	e.st.DeleteSetting(offOne + "musicbrainz")
	if rr := e.do("POST", "/api/v1/follow/listenbrainz/genres", bodyOf(map[string]any{"on": true}), hdr); rr.Code != 200 {
		t.Fatalf("switching on = %d %s", rr.Code, rr.Body)
	}
	e.srv.jobs.Wait()
	if !set() {
		t.Error("Settings → Privacy does not show ListenBrainz while it looks up genres")
	}
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Oxbow"}, Track: "Tide", Album: "Album", TS: 1_700_000_000}); err != nil {
		t.Fatal(err)
	}
	e.st.SetSetting(offOne+"listenbrainz", "1")
	e.srv.lookupGenres(context.Background())
	if len(*asked) != 0 {
		t.Errorf("asked %v while switched off in Privacy", *asked)
	}
}
