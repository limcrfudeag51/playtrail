package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

// fakeJelly answers like Jellyfin: a password gives a token, and /Items finds the text anywhere in a name.
type fakeJelly struct {
	*httptest.Server
	mu      sync.Mutex
	logins  map[string]bool // tokens that work; "key" is an API key
	devices map[string]bool
	n       int
	down    bool
	pic     []byte
}

const jellyItems = `[
 {"Type":"MusicAlbum","Id":"a1","Name":"Record (Deluxe Edition)","AlbumArtist":"Bänd","AlbumArtists":[{"Name":"Bänd"}],"Artists":["Bänd"],"ImageTags":{"Primary":"t"}},
 {"Type":"MusicAlbum","Id":"a2","Name":"Big Mix","AlbumArtist":"Various Artists","AlbumArtists":[{"Name":"Various Artists"}],"Artists":["Singer","Someone"],"ImageTags":{"Primary":"t"}},
 {"Type":"MusicAlbum","Id":"a3","Name":"Hits","AlbumArtists":[{"Name":"Various Artists"}],"Artists":["Singer"],"ImageTags":{"Primary":"t"}},
 {"Type":"MusicAlbum","Id":"a4","Name":"Hits","AlbumArtists":[{"Name":"Various Artists"}],"Artists":["Singer","Band"],"ImageTags":{"Primary":"t"}},
 {"Type":"MusicAlbum","Id":"a5","Name":"Bare","AlbumArtists":[{"Name":"Band"}],"Artists":["Band"],"ImageTags":{}},
 {"Type":"MusicAlbum","Id":"a6","Name":"Unknown","AlbumArtists":[],"Artists":[],"ImageTags":{"Primary":"t"}},
 {"Type":"MusicAlbum","Id":"gone","Name":"Gone","AlbumArtists":[{"Name":"Band"}],"Artists":["Band"],"ImageTags":{"Primary":"t"}},
 {"Type":"Audio","Id":"s1","Name":"Tune","AlbumArtist":"Various Artists","Artists":["Band"],"AlbumId":"a2","AlbumPrimaryImageTag":"t","ImageTags":{}}]`

func newFakeJelly(t *testing.T) *fakeJelly {
	j := &fakeJelly{logins: map[string]bool{"key": true}, devices: map[string]bool{}}
	j.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		j.mu.Lock()
		defer j.mu.Unlock()
		if j.down {
			w.WriteHeader(502)
			return
		}
		auth := r.Header.Get("Authorization")
		path, ok := strings.CutPrefix(r.URL.Path, "/jf")
		if !ok || !strings.HasPrefix(auth, "MediaBrowser ") || strings.Contains(r.URL.RawQuery, "key") {
			t.Errorf("unexpected request %s %q", r.URL, auth)
		}
		if path == "/Users/AuthenticateByName" {
			var in struct{ Username, Pw string }
			json.NewDecoder(r.Body).Decode(&in)
			if in.Pw != "right" {
				w.WriteHeader(401)
				return
			}
			_, device, _ := strings.Cut(auth, `DeviceId="`)
			j.devices[device] = true
			j.n++
			token := fmt.Sprintf("token%d", j.n)
			j.logins[token] = true
			fmt.Fprintf(w, `{"User":{"Id":"u1","Name":"Demo"},"AccessToken":%q}`, token)
			return
		}
		_, token, _ := strings.Cut(auth, `Token="`)
		token = strings.TrimSuffix(token, `"`)
		if !j.logins[token] {
			w.WriteHeader(401)
			return
		}
		q := r.URL.Query()
		switch {
		case path == "/Sessions/Logout":
			delete(j.logins, token)
			w.WriteHeader(204)
		case path == "/Items":
			if (q.Get("userId") == "u1") == (token == "key") {
				t.Errorf("userId %q with %s", q.Get("userId"), token)
			}
			var all []map[string]any
			out := []map[string]any{}
			if err := json.Unmarshal([]byte(jellyItems), &all); err != nil {
				t.Error(err)
			}
			for _, i := range all {
				if i["Type"] == q.Get("includeItemTypes") && strings.Contains(strings.ToLower(i["Name"].(string)), strings.ToLower(q.Get("searchTerm"))) {
					out = append(out, i)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"Items": out})
		case strings.HasSuffix(path, "/Images/Primary") && !strings.Contains(path, "gone"):
			if q.Get("format") != "Jpg" {
				t.Error("may answer with WebP")
			}
			if j.pic != nil {
				w.Write(j.pic)
				return
			}
			fmt.Fprint(w, "pic:"+strings.Split(path, "/")[2])
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(j.Close)
	return j
}

func (j *fakeJelly) works(token string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.logins[token]
}

func jellyPost(e *tenv, body map[string]string) int {
	b, _ := json.Marshal(body)
	return e.do("POST", "/api/v1/jellyfin", strings.NewReader(string(b)), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}).Code
}

func TestJellyfinConnect(t *testing.T) {
	j := newFakeJelly(t)
	base := j.URL + "/jf"
	e := newEnv(t)
	e.login()
	for _, u := range []string{"http://169.254.169.254", base, "ftp://x", "http://8.8.8.8"} {
		if c := jellyPost(e, map[string]string{"url": u, "user": "demo", "password": "right"}); c != 400 {
			t.Fatalf("%s: %d, want it blocked", u, c)
		}
	}
	e.srv.Cfg.AllowLocalAddresses = true
	for _, bad := range []map[string]string{{"user": "demo", "password": "wrong"}, {"user": "demo"}, {"apiKey": "wrong"}, {"apiKey": "key", "user": "demo"}, {}} {
		bad["url"] = base
		if c := jellyPost(e, bad); c != 400 || e.srv.jellyfin().base != "" {
			t.Fatalf("%v: %d", bad, c)
		}
	}
	login := map[string]string{"url": base + "/", "user": "demo", "password": "right"}
	if c := jellyPost(e, login); c != 200 {
		t.Fatalf("login: %d", c)
	}
	if got := e.srv.jellyfin(); got != (jellySettings{base, "Demo", "u1", "token1"}) {
		t.Fatalf("stored %+v", got)
	}
	var kept int
	e.st.DB.QueryRow(`SELECT count(*) FROM settings WHERE v LIKE '%right%'`).Scan(&kept)
	if body := e.do("GET", "/api/v1/jellyfin", nil, nil).Body.String(); kept != 0 || strings.Contains(body, "token1") || !strings.Contains(body, `"on":true`) {
		t.Fatalf("password kept %d times; the page gets %s", kept, body)
	}
	if c := jellyPost(e, map[string]string{"url": base, "user": "demo", "password": "wrong"}); c != 400 || e.srv.jellyfin().token != "token1" || !j.works("token1") {
		t.Fatal("a failed reconnect must leave the connection alone")
	}
	if c := jellyPost(e, login); c != 200 || j.works("token1") || !j.works("token2") || len(j.devices) != 2 {
		t.Fatalf("a reconnect ends the earlier login: %d, %v, %v", c, j.logins, j.devices)
	}
	if c := jellyPost(e, map[string]string{"url": base, "apiKey": "key"}); c != 200 || j.works("token2") {
		t.Fatalf("switching to a key: %d", c)
	}
	hdr := map[string]string{"X-Playtrail": "1"}
	if b := e.do("DELETE", "/api/v1/jellyfin", nil, hdr).Body.String(); !strings.Contains(b, `"revoked":true`) || !j.works("key") || e.srv.jellyfin().base != "" {
		t.Fatalf("disconnect: %s; an API key must stay in Jellyfin", b)
	}
	jellyPost(e, login)
	j.mu.Lock()
	j.down = true
	j.mu.Unlock()
	if b := e.do("DELETE", "/api/v1/jellyfin", nil, hdr).Body.String(); !strings.Contains(b, `"revoked":false`) || e.srv.jellyfin().base != "" {
		t.Fatalf("disconnect while Jellyfin is down: %s", b)
	}
}

func TestJellyfinFromTheEnvironmentAndSwitch(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.srv.Cfg.JellyfinURL, e.srv.Cfg.JellyfinKey = "http://jellyfin:8096", "key"
	lib := jellyLibrary{e.srv}
	if !lib.Connected() || jellyPost(e, map[string]string{"url": "http://10.0.0.1", "apiKey": "x"}) != 409 {
		t.Fatal("the environment decides")
	}
	setOut(t, e, "", false)
	if !lib.Connected() {
		t.Fatal("your own server is not an outside service")
	}
	setOut(t, e, "jellyfin", false)
	if lib.Connected() || e.srv.jellyfinSet().base == "" {
		t.Fatal("paused, but remembered")
	}
}

func TestJellyfinCovers(t *testing.T) {
	j := newFakeJelly(t)
	e := newEnv(t)
	e.srv.Cfg.AllowLocalAddresses = true
	e.srv.Cfg.JellyfinURL, e.srv.Cfg.JellyfinKey = j.URL+"/jf", "key"
	lib := jellyLibrary{e.srv}
	for _, c := range []struct {
		m    store.Missing
		want string
	}{
		{store.Missing{Name: "Record", Artist: "Band"}, "a1"},
		{store.Missing{Name: "Record (Remastered)", Artist: "Band"}, "a1"},
		{store.Missing{Name: "Record", Artist: "Someone"}, ""},
		{store.Missing{Name: "Big Mix", Artist: "Singer"}, "a2"}, // a compilation, by an artist on it
		{store.Missing{Name: "Big Mix", Artist: "Nobody"}, ""},
		{store.Missing{Name: "Hits", Artist: "Singer"}, ""}, // two albums with this title
		{store.Missing{Name: "Bare", Artist: "Band"}, ""},   // no picture
		{store.Missing{Name: "Gone", Artist: "Band"}, ""},   // the picture disappeared
		{store.Missing{Name: "Unknown", Artist: "Band"}, ""},
		{store.Missing{Name: "Tune", Artist: "Band", Loose: true}, "a2"},
		{store.Missing{Name: "Tune", Artist: "Band"}, ""},
	} {
		if raw, id, err := lib.Cover(t.Context(), c.m); err != nil || id != c.want || (id != "" && string(raw) != "pic:"+id) {
			t.Errorf("%+v: got %q %q %v, want %q", c.m, id, raw, err, c.want)
		}
	}
	e.srv.Cfg.JellyfinKey = "revoked"
	if _, _, err := lib.Cover(t.Context(), store.Missing{Name: "Record", Artist: "Band"}); err == nil {
		t.Error("a refused login is not the same as no cover")
	}
}

// The whole way: a missing cover is fetched from Jellyfin, offered as a suggestion, and gone from the notes with the album.
func TestJellyfinCoverIsSaved(t *testing.T) {
	j := newFakeJelly(t)
	j.pic = tinyPNG(t)
	e := newEnv(t)
	e.login()
	e.srv.Cfg.AllowLocalAddresses = true
	e.add("Band", "Record", "One", 1700000000)
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: filepath.Join(t.TempDir(), "images"), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Libraries: e.srv.Libraries()}
	if c := jellyPost(e, map[string]string{"url": j.URL + "/jf", "user": "demo", "password": "right"}); c != 200 {
		t.Fatalf("login: %d", c)
	}
	album := e.idOf("albums", "Record")
	got, err := e.srv.Art.Suggest(t.Context(), "album", album)
	if err != nil || len(got.Offers) != 1 || got.Offers[0].Source != "jellyfin" || got.Libraries["jellyfin"] != "found" || len(got.Libraries) != 1 {
		t.Fatalf("suggestions %+v %v", got, err)
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { e.srv.Art.Run(stop, time.Second); close(done) }()
	for range 500 {
		if e.st.Setting(store.LibraryCoverKey("jellyfin", album), "") != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(stop)
	<-done
	if e.st.Image("album", album) == "" || e.st.Setting(store.LibraryCoverKey("jellyfin", album), "") != "a1" {
		t.Fatal("no cover from Jellyfin")
	}
}

func TestAddressSettingsKeepTheirOldNames(t *testing.T) {
	t.Setenv("PLAYTRAIL_PASSWORD", "a-good-password")
	check := func(private, local bool) {
		t.Helper()
		if c, err := LoadConfig(); err != nil || c.AllowPrivateAddresses != private || c.AllowLocalAddresses != local {
			t.Fatalf("private %v, local %v, %v", c.AllowPrivateAddresses, c.AllowLocalAddresses, err)
		}
	}
	check(true, false)
	t.Setenv("PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME", "false")
	t.Setenv("PLAYTRAIL_ALLOW_LOCAL_NAVIDROME", "true")
	check(false, true)
	t.Setenv("PLAYTRAIL_ALLOW_PRIVATE_ADDRESSES", "true")
	t.Setenv("PLAYTRAIL_ALLOW_LOCAL_ADDRESSES", "false")
	check(true, false)
	t.Setenv("PLAYTRAIL_JELLYFIN_URL", "http://jellyfin:8096")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("an address without a key")
	}
}
