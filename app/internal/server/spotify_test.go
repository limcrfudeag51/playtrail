package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func TestSpotifyLinks(t *testing.T) {
	oldLabs, oldPage := spLabs, spPage
	t.Cleanup(func() { spLabs, spPage = oldLabs, oldPage })
	track, album, artist := strings.Repeat("1", 22), strings.Repeat("2", 22), strings.Repeat("3", 22)
	asked, on := []string{}, "Harbour Lights"
	mux := http.NewServeMux()
	mux.HandleFunc("/labs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("artist_name")+"|"+q.Get("release_name")+"|"+q.Get("track_name"))
		fmt.Fprintf(w, `[{"spotify_track_ids":["%s"]}]`, track)
	})
	mux.HandleFunc("/track/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `<meta property="og:description" content="Tide &amp; Co · %s · Song · 2020"/><meta name="music:album" content="https://open.spotify.com/album/%s"/><meta name="music:musician" content="https://open.spotify.com/artist/%s"/><meta name="music:musician_description" content="Tide &amp; Co"/>`, on, album, artist)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	spLabs, spPage = srv.URL+"/labs", srv.URL+"/track/"

	e := newEnv(t)
	e.login()
	for i, l := range []store.Listen{{Track: "Rope", Album: "Harbour Lights"}, {Track: "Sail", Album: "Best Of"}} {
		l.Artists, l.TS = []string{"Tide & Co"}, int64(1_700_000_000+i*600)
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q string) (n int64) { e.st.DB.QueryRow(q).Scan(&n); return n }
	link := func(kind string, id int64) (out struct{ App, Web string }) {
		json.Unmarshal(e.do("GET", fmt.Sprintf("/api/v1/spotify/%s/%d", kind, id), nil, nil).Body.Bytes(), &out)
		return out
	}
	rope, lights, best, tide := id(`SELECT id FROM tracks WHERE title='Rope'`), id(`SELECT id FROM albums WHERE title='Harbour Lights'`), id(`SELECT id FROM albums WHERE title='Best Of'`), id(`SELECT id FROM artists`)
	for _, x := range []struct {
		kind string
		id   int64
		want string
	}{{"track", rope, track}, {"album", lights, album}, {"artist", tide, artist}} {
		if got := link(x.kind, x.id); got.App != "spotify:"+x.kind+":"+x.want || got.Web != "https://open.spotify.com/"+x.kind+"/"+x.want {
			t.Errorf("%s: %+v", x.kind, got)
		}
	}
	n := len(asked)
	if link("track", rope); len(asked) != n || asked[0] != "Tide & Co|Harbour Lights|Rope" {
		t.Errorf("a found link is asked again: %v", asked)
	}
	if got := link("album", best); got.App != "spotify:search:Tide%20&%20Co%20Best%20Of" {
		t.Errorf("the track is on another album: %+v", got)
	}
	e.st.DB.Exec(`UPDATE links SET spotify='javascript:x' WHERE kind='track'`)
	e.st.SetSetting(offOne+spService, "1")
	if n = len(asked); link("track", rope).App != "spotify:search:Tide%20&%20Co%20Rope" || len(asked) != n {
		t.Errorf("switched off, with an unusable link: %+v", link("track", rope))
	}
	for _, p := range []string{"track/999", "genre/1"} {
		if c := e.do("GET", "/api/v1/spotify/"+p, nil, nil).Code; c != 404 {
			t.Errorf("%s = %d", p, c)
		}
	}
}
