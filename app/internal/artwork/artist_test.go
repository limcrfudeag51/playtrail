package artwork

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The song tells which "Glass" is meant, and MusicBrainz being off means not asking at all.
func TestArtistMBID(t *testing.T) {
	asked := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("query")
		w.Write([]byte(`{"recordings":[
			{"title":"Dawn","artist-credit":[{"name":"Glass","artist":{"id":"wrong","name":"Glass"}}]},
			{"title":"Dawn","artist-credit":[{"name":"Host","joinphrase":" & ","artist":{"id":"host","name":"Host"}},{"name":"GLASS","artist":{"id":"right","name":"Glass"}}]},
			{"title":"Dusk (live)","artist-credit":[{"name":"Glass","artist":{"id":"right","name":"Glass"}}]}]}`))
	}))
	t.Cleanup(srv.Close)
	old := mbGap
	mbGap = 0
	t.Cleanup(func() { mbGap = old })
	ep := Endpoints{MusicBrainz: srv.URL}
	f := &Fetcher{Sources: Sources(map[string]bool{"caa": true, "musicbrainz": true}, ep, srv.Client())}
	id, err := f.ArtistMBID(context.Background(), "Glass", []string{"Dusk - 2011 Remaster", `(Say) "Dawn"`})
	if id != "right" || err != nil {
		t.Errorf("id = %q, %v", id, err)
	}
	if want := `(recording:"Dusk" OR recording:"(Say) \"Dawn\"") AND artist:"Glass"`; asked != want {
		t.Errorf("asked %s, want %s", asked, want)
	}
	asked = ""
	off := &Fetcher{Sources: Sources(map[string]bool{"caa": true}, ep, srv.Client())}
	if id, err := off.ArtistMBID(context.Background(), "Glass", []string{"Dusk"}); id != "" || err != nil || asked != "" || off.KnowsArtists() {
		t.Errorf("without MusicBrainz: %q, %v, asked %q", id, err, asked)
	}
}

// The other lookups can make MusicBrainz busy just before: that short pause is waited out.
func TestArtistMBIDWaits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"recordings":[{"title":"Dusk","artist-credit":[{"name":"Glass","artist":{"id":"right","name":"Glass"}}]}]}`))
	}))
	t.Cleanup(srv.Close)
	c := &caa{ep: Endpoints{MusicBrainz: srv.URL}, hc: srv.Client(), mbs: true}
	c.lane.until = time.Now().Add(50 * time.Millisecond)
	f := &Fetcher{Sources: []Source{c}}
	if id, err := f.ArtistMBID(context.Background(), "Glass", []string{"Dusk"}); id != "right" || err != nil {
		t.Errorf("id = %q, %v", id, err)
	}
	c.lane.until = time.Now().Add(time.Hour)
	if id, err := f.ArtistMBID(context.Background(), "Glass", []string{"Dusk"}); id != "" || err == nil {
		t.Errorf("an hour's pause: %q, %v", id, err)
	}
}
