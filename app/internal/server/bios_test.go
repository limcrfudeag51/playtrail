package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func TestBioText(t *testing.T) {
	credit := ` <a href="https://www.last.fm/music/X">Read more on Last.fm</a>. User-contributed text is available under the Creative Commons By-SA License; additional terms may apply.`
	for raw, want := range map[string]string{
		"A band.\n\nFrom <b>here</b> &amp; there." + credit:       "A band.\n\nFrom here & there.",
		"1) A metal band. Formed in 2006.\n\n2) A trio." + credit: "A metal band. Formed in 2006.",
		"1. Only one.\nMore." + credit:                            "1. Only one.\nMore.",
		credit:                                                    "",
	} {
		if got := bioText(raw); got != want {
			t.Errorf("bioText(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestArtistBio(t *testing.T) {
	oldPause, oldAPI := bioPause, fmAPI
	t.Cleanup(func() { bioPause, fmAPI = oldPause, oldAPI })
	bioPause = 0
	asked := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		asked = append(asked, q.Get("artist")+" "+q.Get("lang"))
		text := "About " + q.Get("artist")
		if q.Get("lang") == "nl" {
			text = ""
		}
		fmt.Fprintf(w, `{"artist":{"url":"https://www.last.fm/music/X","bio":{"content":"%s <a href=\"x\">Read more on Last.fm</a>"}}}`, text)
	}))
	t.Cleanup(srv.Close)
	fmAPI = srv.URL + "/"

	e := newEnv(t)
	e.login()
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Aster Vale"}, Track: "Song", Album: "Album", TS: 1_700_000_000}); err != nil {
		t.Fatal(err)
	}
	var id int64
	e.st.DB.QueryRow(`SELECT id FROM artists`).Scan(&id)
	ask := func(query string) (out struct {
		Text, URL string
		Pending   bool
	}) {
		json.Unmarshal(e.do("GET", fmt.Sprintf("/api/v1/artist/%d/bio%s", id, query), nil, nil).Body.Bytes(), &out)
		return out
	}
	e.st.SetSetting("follow_fm_key", strings.Repeat("a", 32))
	if b := ask("?wait=1"); b.Text != "" || len(asked) != 0 {
		t.Fatalf("switched off: %+v, asked %v", b, asked)
	}
	e.st.SetSetting(bioSwitch, "1")
	if b := ask(""); !b.Pending || len(asked) != 0 {
		t.Fatalf("not looked up yet: %+v, asked %v", b, asked)
	}
	if b := ask("?wait=1"); b.Text != "About Aster Vale" || b.URL == "" {
		t.Fatalf("looked up: %+v", b)
	}
	if b := ask(""); b.Text != "About Aster Vale" || b.Pending {
		t.Fatalf("stored: %+v", b)
	}
	if b := ask("?wait=1&lang=nl"); b.Text != "About Aster Vale" {
		t.Errorf("no Dutch bio: %+v, want the English one", b)
	}
	if got := strings.Join(asked, ","); got != "Aster Vale en,Aster Vale nl,Aster Vale en" {
		t.Errorf("asked %s", got)
	}
	if err := e.st.Rename("artist", id, "Aster Vale Trio"); err != nil {
		t.Fatal(err)
	}
	if b := ask(""); !b.Pending || b.Text != "" {
		t.Errorf("another name is another artist: %+v", b)
	}
	e.srv.Cfg.LoginGate, e.jar = false, nil
	e.h = e.srv.Handler()
	e.srv.bioMu.Lock() // a lookup is running: a visitor gets an answer at once
	if b := ask(""); !b.Pending {
		t.Errorf("a visitor cannot read it: %+v", b)
	}
	if b := ask("?wait=1"); b.Text != "" || len(asked) != 3 {
		t.Errorf("a visitor waits in line: %+v, asked %v", b, asked)
	}
	e.srv.bioMu.Unlock()
	if rr := e.do("GET", "/api/v1/artist/999/bio", nil, nil); rr.Code != 404 {
		t.Errorf("unknown artist = %d", rr.Code)
	}
}

func TestOwnBio(t *testing.T) {
	const theirs = "Aster Vale is a band from a town by the sea. They formed in 2006."
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		fmt.Fprintf(w, `{"artist":{"url":"https://www.last.fm/music/X","bio":{"content":%q}}}`, theirs)
	}))
	t.Cleanup(srv.Close)
	oldPause, oldAPI := bioPause, fmAPI
	bioPause, fmAPI = 0, srv.URL+"/"
	t.Cleanup(func() { bioPause, fmAPI = oldPause, oldAPI })

	e := newEnv(t)
	e.login()
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Aster Vale"}, Track: "Song", Album: "Album", TS: 1_700_000_000}); err != nil {
		t.Fatal(err)
	}
	var id int64
	e.st.DB.QueryRow(`SELECT id FROM artists`).Scan(&id)
	ask := func(query string) (out struct {
		Text, URL    string
		Own, Pending bool
	}) {
		json.Unmarshal(e.do("GET", fmt.Sprintf("/api/v1/artist/%d/bio%s", id, query), nil, nil).Body.Bytes(), &out)
		return out
	}
	save := func(id int64, text string) int {
		body, _ := json.Marshal(map[string]any{"text": text})
		return e.do("POST", fmt.Sprintf("/api/v1/artists/%d/bio", id), bytes.NewReader(body), map[string]string{"X-Playtrail": "1"}).Code
	}
	if code := save(id, "  My own words.\r\n\r\nMore.  "); code != 200 {
		t.Fatalf("save = %d", code)
	}
	if b := ask(""); b.Text != "My own words.\n\nMore." || !b.Own || b.URL != "" { // also with Last.fm switched off
		t.Fatalf("own bio: %+v", b)
	}
	e.st.SetSetting("follow_fm_key", strings.Repeat("a", 32))
	e.st.SetSetting(bioSwitch, "1")
	if err := e.st.Rename("artist", id, "Aster Vale Trio"); err != nil {
		t.Fatal(err)
	}
	if b := ask("?wait=1&lang=nl"); !b.Own || b.Pending || asked != 0 {
		t.Errorf("own bio after a rename, in another language: %+v, asked %d times", b, asked)
	}
	if code := save(id, ""); code != 200 {
		t.Fatalf("clear = %d", code)
	}
	if b := ask("?wait=1"); b.Text != theirs || b.Own {
		t.Errorf("an empty bio brings back the one of Last.fm: %+v", b)
	}
	save(id, "Aster Vale is a band from a town by the sea. I saw them in 2019.")
	if b := ask(""); !b.Own || b.URL == "" {
		t.Errorf("a bio that keeps a sentence of Last.fm has to name it: %+v", b)
	}
	if code := save(999, "x"); code != 404 {
		t.Errorf("unknown artist = %d", code)
	}
	if code := save(id, strings.Repeat("x", 20_001)); code != 400 {
		t.Errorf("too long = %d", code)
	}
}
