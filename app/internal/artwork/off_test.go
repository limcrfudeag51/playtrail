package artwork

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

type offGate map[string]bool

func (g offGate) May(s string) bool { return !g["all"] && !g[s] }
func (g offGate) Note(string)       {}

func TestSwitchedOffSourcesAreNotAsked(t *testing.T) {
	oldMB, oldIT := mbGap, itunesGap
	mbGap, itunesGap = 0, 0
	defer func() { mbGap, itunesGap = oldMB, oldIT }()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: "Record", TS: 1700000000})
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/mb") {
			w.Write([]byte(`{"release-groups":[]}`))
			return
		}
		w.Write([]byte(`{"data":[],"results":[]}`))
	}))
	defer srv.Close()
	hc := &http.Client{Transport: egress.Transport{}}
	gate := offGate{"all": true}
	f := &Fetcher{Store: st, Dir: t.TempDir(), Gate: gate, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sources: Sources(map[string]bool{"caa": true, "musicbrainz": true, "deezer": true, "itunes": true},
			Endpoints{Deezer: srv.URL + "/deezer", MusicBrainz: srv.URL + "/mb", CAA: srv.URL + "/caa", ITunes: srv.URL + "/itunes"}, hc)}
	left := func() (tries, years int) {
		st.DB.QueryRow(`SELECT (SELECT count(*) FROM image_tries),(SELECT count(*) FROM album_years)`).Scan(&tries, &years)
		return
	}
	run := func() {
		asked = nil
		f.round(t.Context(), 50)
		f.yearRound(t.Context(), 50)
	}
	run()
	if tries, years := left(); len(asked) != 0 || tries != 0 || years != 0 || f.Searching() {
		t.Fatalf("everything off: asked %v, tries %d, years %d", asked, tries, years)
	}
	delete(gate, "all")
	gate["musicbrainz"], gate["deezer"] = true, true
	run()
	for _, p := range asked {
		if !strings.HasPrefix(p, "/itunes") {
			t.Fatalf("only iTunes is on, but %v was asked", asked)
		}
	}
	if len(asked) == 0 {
		t.Fatal("iTunes was not asked")
	}
	if err := st.ForgetMisses(); err != nil {
		t.Fatal(err)
	}
	if tries, years := left(); tries != 0 || years != 0 {
		t.Fatalf("misses are still remembered: tries %d, years %d", tries, years)
	}
	delete(gate, "musicbrainz")
	run()
	if !strings.Contains(strings.Join(asked, " "), "/mb/") {
		t.Fatalf("MusicBrainz is on again but was not asked: %v", asked)
	}
}

// The queue per service is shared by all accounts, so one that switched a service off must not cause a pause for the others.
func TestSwitchedOffIsNoFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) }))
	defer srv.Close()
	hc := &http.Client{Transport: egress.Transport{}}
	var l lane
	var v struct{}
	off := egress.To(egress.With(t.Context(), offGate{"deezer": true}), "deezer")
	for range maxFails + 1 {
		if err := l.get(off, hc, 0, srv.URL, &v); !errors.Is(err, egress.ErrOff) {
			t.Fatalf("switched off, got %v", err)
		}
	}
	if err := l.get(egress.To(egress.With(t.Context(), egress.Open{}), "deezer"), hc, 0, srv.URL, &v); err != nil {
		t.Fatalf("the other account: %v", err)
	}
}
