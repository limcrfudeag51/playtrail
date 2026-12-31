package server

import (
	"bytes"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/egress"
	"playtrail/internal/store"
)

type syncBuf struct {
	sync.Mutex
	bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) { b.Lock(); defer b.Unlock(); return b.Buffer.Write(p) }
func (b *syncBuf) String() string              { b.Lock(); defer b.Unlock(); return b.Buffer.String() }

type broken struct{}

func (broken) RoundTrip(*http.Request) (*http.Response, error) { return nil, errors.New("no route") }

// logOf plays a track while every lookup fails, and returns what the log says about it.
func logOf(t *testing.T, titles bool) string {
	t.Helper()
	e, buf := newEnv(t), &syncBuf{}
	e.srv.Log = NewLog(buf, titles)
	e.srv.HTTP.Transport = egress.Transport{Gate: e.srv, Next: broken{}}
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: filepath.Join(e.dir, "images"), Gate: e.srv, ImageTransport: broken{}, Log: e.srv.Log,
		Sources: artwork.Sources(map[string]bool{"caa": true, "musicbrainz": true, "deezer": true, "itunes": true}, artwork.DefaultEndpoints(), &http.Client{Transport: egress.Transport{Next: broken{}}})}
	e.h = e.srv.Handler()
	e.login()
	tok := e.token()
	for _, kind := range []string{"playing_now", "single", "import"} {
		body := `{"listen_type":"` + kind + `","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Zanzibarband","track_name":"Quokkasong","release_name":"Wombatrecord","additional_info":{"release_mbid":"11111111-1111-1111-1111-111111111111"}}}]}`
		if rr := e.do("POST", "/1/submit-listens", strings.NewReader(body), map[string]string{"Authorization": "Token " + tok}); rr.Code != 200 {
			t.Fatalf("%s: %d", kind, rr.Code)
		}
	}
	e.st.AddListen(store.Listen{Artists: []string{"Zanzibarband"}, Track: "Quokkasong 2", Album: "Wombatrecord 2", TS: 1700000900}) // no id: searched by name
	stop := make(chan struct{})
	time.AfterFunc(1500*time.Millisecond, func() { close(stop) })
	e.srv.Art.Run(stop, time.Hour)
	e.srv.ensureDiscs(1)
	e.srv.Wait()
	return buf.String()
}

func TestLogHoldsNoTitles(t *testing.T) {
	t.Parallel()
	log := logOf(t, false)
	for _, name := range []string{"zanzibar", "quokka", "wombat"} {
		if i := strings.Index(strings.ToLower(log), name); i >= 0 {
			t.Errorf("the log holds %q: …%s…", name, log[max(0, i-160):min(len(log), i+60)])
		}
	}
	for _, want := range []string{"msg=scrobble", "picture lookup failed", "https://api.deezer.com/…", "fetching discs failed"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q, so this test proves nothing about it:\n%s", want, log)
		}
	}
	if log := logOf(t, true); !strings.Contains(log, "Quokkasong") {
		t.Error("PLAYTRAIL_LOG_TITLES must put the names back")
	}
}
