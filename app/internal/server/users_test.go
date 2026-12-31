package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"playtrail/internal/store"
)

func newHub(t *testing.T, dir string) *Hub {
	t.Helper()
	h, err := NewHub(Config{DataDir: dir, Password: "main-password", LoginGate: true, RelayURL: "http://relay.example", RelayToken: "x"}, func(c Config) (*Server, func(), error) {
		if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
			return nil, nil, err
		}
		st, err := store.Open(filepath.Join(c.DataDir, "playtrail.db"))
		if err != nil {
			return nil, nil, err
		}
		s := New(st, c, fstest.MapFS{"index.html": {Data: []byte("x")}}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		s.loginLimit.max = 1000
		return s, func() { st.Close() }, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// call sends a request as the holder of cookie/token and returns the status, body and any new cookie.
func call(h http.Handler, method, path, body, cookie, token string) (int, string, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("X-Playtrail", "1")
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	if token != "" {
		r.Header.Set("Authorization", "Token "+token)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, r)
	for _, c := range rr.Result().Cookies() {
		return rr.Code, rr.Body.String(), c.Value
	}
	return rr.Code, rr.Body.String(), ""
}

func TestChangedMainPasswordEndsSessions(t *testing.T) {
	dir := t.TempDir()
	h := newHub(t, dir)
	_, _, c := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	if _, b, _ := call(h, "GET", "/api/v1/me", "", "", ""); strings.Contains(b, "admin\",") {
		t.Fatalf("the name shows without a login: %s", b)
	}
	h.Close()
	h = newHub(t, dir) // same password: still logged in
	if code, _, _ := call(h, "GET", "/api/v1/tokens", "", c, ""); code != 200 {
		t.Fatalf("after restart: %d", code)
	}
	h.main.srv.Cfg.Password = "another-password"
	if err := h.keepMainPassword(); err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if code, _, _ := call(h, "GET", "/api/v1/tokens", "", c, ""); code != 401 {
		t.Fatalf("old session after a new password: %d", code)
	}
	if code, _, _ := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", ""); code != 401 {
		t.Fatalf("old password: %d", code)
	}
	if code, _, _ := call(h, "POST", "/api/v1/login", `{"password":"another-password"}`, "", ""); code != 200 {
		t.Fatalf("new password: %d", code)
	}
}

func TestLeftoverFolderIsNotReused(t *testing.T) {
	dir := t.TempDir()
	h := newHub(t, dir)
	defer h.Close()
	old := filepath.Join(dir, "users", "ghost")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(old, "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	st.AddListen(store.Listen{Artists: []string{"Band"}, Track: "Old Tune", TS: 1700000000})
	st.Close()
	_, _, admin := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	if code, b, _ := call(h, "POST", "/api/v1/users", `{"name":"ghost","password":"ghost-secret-1"}`, admin, ""); code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	if n, _ := h.users["ghost"].srv.St.Count(0); n != 0 {
		t.Fatal("the new user got the old history")
	}
}

func TestUsersAreSeparate(t *testing.T) {
	dir := t.TempDir()
	h := newHub(t, dir)
	defer func() { h.Close() }()
	login := func(name, pw string) (int, string) {
		code, _, c := call(h, "POST", "/api/v1/login", `{"username":"`+name+`","password":"`+pw+`"}`, "", "")
		return code, c
	}
	expect := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %d, want %d", what, got, want)
		}
	}
	_, admin := login("", "main-password")
	do := func(method, path, body, cookie string) int {
		c, _, _ := call(h, method, path, body, cookie, "")
		return c
	}

	expect("path as name", do("POST", "/api/v1/users", `{"name":"../x","password":"anna-secret-1"}`, admin), 400)
	expect("weak password", do("POST", "/api/v1/users", `{"name":"anna","password":"short"}`, admin), 400)
	expect("the admin's own name", do("POST", "/api/v1/users", `{"name":"Admin","password":"anna-secret-1"}`, admin), 409)
	expect("not logged in", do("POST", "/api/v1/users", `{"name":"anna","password":"anna-secret-1"}`, ""), 401)
	expect("add", do("POST", "/api/v1/users", `{"name":"Anna","password":"anna-secret-1"}`, admin), 200)
	expect("add twice", do("POST", "/api/v1/users", `{"name":"anna","password":"anna-secret-1"}`, admin), 409)

	for _, c := range [][2]string{{"anna", "main-password"}, {"admin", "anna-secret-1"}, {"", "anna-secret-1"}, {"nobody", "main-password"}, {"anna", ""}, {"nobody", ""}} {
		if code, _ := login(c[0], c[1]); code != 401 {
			t.Fatalf("login %v: got %d, want 401", c, code)
		}
	}
	_, anna := login("ANNA", "anna-secret-1")
	expect("anna lists users", do("GET", "/api/v1/users", "", anna), 403)
	expect("anna adds a user", do("POST", "/api/v1/users", `{"name":"eve","password":"eve-secret-1"}`, anna), 403)
	expect("anna changes a password", do("POST", "/api/v1/users/anna/password", `{"password":"new-secret-1"}`, anna), 403)
	expect("anna removes a user", do("DELETE", "/api/v1/users/anna", "", anna), 403)

	// a listen sent with Anna's key is Anna's only, even from a browser where the admin is logged in
	_, body, _ := call(h, "POST", "/api/v1/tokens", `{"label":"phone"}`, anna, "")
	token := strings.Split(strings.Split(body, `"token":"`)[1], `"`)[0]
	code, _, _ := call(h, "POST", "/1/submit-listens", `{"listen_type":"single","payload":[{"listened_at":1700000000,"track_metadata":{"artist_name":"Band","track_name":"Annas Tune"}}]}`, admin, token)
	expect("submit", code, 200)
	if _, b, _ := call(h, "GET", "/api/v1/history", "", anna, ""); !strings.Contains(b, "Annas Tune") {
		t.Fatalf("anna's history: %s", b)
	}
	if c, b, _ := call(h, "GET", "/api/v1/history", "", admin, ""); c != 200 || strings.Contains(b, "Annas Tune") {
		t.Fatalf("admin sees anna's listen: %d %s", c, b)
	}
	if _, b, _ := call(h, "GET", "/api/v1/tokens", "", admin, ""); strings.Contains(b, "phone") {
		t.Fatal("admin sees anna's API key")
	}
	var queued int
	h.users["anna"].srv.St.DB.QueryRow(`SELECT count(*) FROM relay_queue`).Scan(&queued)
	expect("anna's listens on the admin's relay", queued, 0)

	// a restart keeps users, sessions and data
	h.Close()
	h = newHub(t, dir)
	if _, b, _ := call(h, "GET", "/api/v1/history", "", anna, ""); !strings.Contains(b, "Annas Tune") {
		t.Fatalf("after restart: %s", b)
	}

	expect("new password", do("POST", "/api/v1/users/anna/password", `{"password":"anna-secret-2"}`, admin), 200)
	expect("old session", do("GET", "/api/v1/history", "", anna), 401)
	if code, _ := login("anna", "anna-secret-1"); code != 401 {
		t.Fatal("old password still works")
	}
	_, anna = login("anna", "anna-secret-2")

	expect("remove", do("DELETE", "/api/v1/users/anna", "", admin), 200)
	expect("session of removed user", do("GET", "/api/v1/history", "", anna), 401)
	code, _, _ = call(h, "POST", "/1/submit-listens", `{"listen_type":"single","payload":[]}`, "", token)
	expect("key of removed user", code, 401)
	if m, _ := filepath.Glob(filepath.Join(dir, "users", "removed.anna.*", "playtrail.db")); len(m) != 1 {
		t.Fatalf("removed data must be kept: %v", m)
	}
	expect("same name again", do("POST", "/api/v1/users", `{"name":"anna","password":"anna-secret-3"}`, admin), 200)
	_, anna = login("anna", "anna-secret-3")
	if _, b, _ := call(h, "GET", "/api/v1/history", "", anna, ""); strings.Contains(b, "Annas Tune") {
		t.Fatal("a new user sees the old user's history")
	}

	snap := filepath.Join(t.TempDir(), "snap.db")
	if _, err := h.main.srv.St.DB.Exec(`VACUUM INTO ?`, snap); err != nil {
		t.Fatal(err)
	}
	if err := scrubBackupDB(snap); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(snap)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM users`).Scan(&n)
	expect("users in a backup", n, 0)
}

func TestUserChangesOwnPassword(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	login := func(name, pw string) (int, string) {
		code, _, c := call(h, "POST", "/api/v1/login", `{"username":"`+name+`","password":"`+pw+`"}`, "", "")
		return code, c
	}
	_, admin := login("", "main-password")
	call(h, "POST", "/api/v1/users", `{"name":"anna","password":"anna-secret-1"}`, admin, "")
	call(h, "POST", "/api/v1/users", `{"name":"bob","password":"anna-secret-1"}`, admin, "")
	_, here := login("anna", "anna-secret-1")
	_, elsewhere := login("anna", "anna-secret-1")
	for _, c := range []struct {
		what, body, cookie string
		want               int
	}{
		{"not logged in", `{"current":"anna-secret-1","password":"anna-secret-2"}`, "", 401},
		{"wrong current password", `{"current":"nope-nope-1","password":"anna-secret-2"}`, here, 403},
		{"no current password", `{"password":"anna-secret-2"}`, here, 403},
		{"weak password", `{"current":"anna-secret-1","password":"short"}`, here, 400},
		{"main user", `{"current":"main-password","password":"main-password-2"}`, admin, 400},
		{"right", `{"current":"anna-secret-1","password":"anna-secret-2"}`, here, 200},
	} {
		if code, b, _ := call(h, "POST", "/api/v1/password", c.body, c.cookie, ""); code != c.want {
			t.Fatalf("%s: got %d, want %d: %s", c.what, code, c.want, b)
		}
	}
	for _, c := range []struct {
		what, cookie string
		want         int
	}{{"this session", here, 200}, {"other session", elsewhere, 401}, {"main user's session", admin, 200}} {
		if code, _, _ := call(h, "GET", "/api/v1/tokens", "", c.cookie, ""); code != c.want {
			t.Fatalf("%s: got %d, want %d", c.what, code, c.want)
		}
	}
	for _, c := range []struct {
		name, pw string
		want     int
	}{{"anna", "anna-secret-1", 401}, {"anna", "anna-secret-2", 200}, {"bob", "anna-secret-1", 200}, {"", "main-password", 200}} {
		if code, _ := login(c.name, c.pw); code != c.want {
			t.Fatalf("login %s/%s: got %d, want %d", c.name, c.pw, code, c.want)
		}
	}
	h.users["anna"].srv.loginLimit.max = 0
	if code, _, _ := call(h, "POST", "/api/v1/password", `{"current":"anna-secret-2","password":"anna-secret-3"}`, here, ""); code != 429 {
		t.Fatalf("too many tries: %d", code)
	}
}

func TestMeSendsVersion(t *testing.T) {
	old := Version
	Version = "v9.9.9"
	defer func() { Version = old }()
	h := newHub(t, t.TempDir())
	defer h.Close()
	if _, b, _ := call(h, "GET", "/api/v1/me", "", "", ""); !strings.Contains(b, `"version":"v9.9.9"`) {
		t.Fatalf("no version in /me: %s", b)
	}
}

func TestRemovedDataCanGoForGood(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	h := newHub(t, dir)
	defer h.Close()
	_, _, c := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	add := func(name string) {
		t.Helper()
		if code, b, _ := call(h, "POST", "/api/v1/users", `{"name":"`+name+`","password":"some-password"}`, c, ""); code != 200 {
			t.Fatalf("add %s: %d %s", name, code, b)
		}
	}
	folders := func() (out []string) {
		fs, _ := os.ReadDir(filepath.Join(dir, "users"))
		for _, f := range fs {
			out = append(out, f.Name())
		}
		return out
	}
	list := func() []removedUser {
		_, b, _ := call(h, "GET", "/api/v1/users", "", c, "")
		var out struct{ Removed []removedUser }
		if err := json.Unmarshal([]byte(b), &out); err != nil {
			t.Fatal(b, err)
		}
		return out.Removed
	}
	add("anna")
	add("bob")
	add("carl")
	if code, b, _ := call(h, "DELETE", "/api/v1/users/anna?data=erase", "", c, ""); code != 200 {
		t.Fatalf("erase: %d %s", code, b)
	}
	if got := folders(); len(got) != 2 || len(list()) != 0 {
		t.Fatalf("anna's data is still there: %v", got)
	}
	call(h, "DELETE", "/api/v1/users/bob", "", c, "")
	kept := list()
	if len(kept) != 1 || kept[0].Name != "bob" || kept[0].Size == 0 || kept[0].At == 0 {
		t.Fatalf("bob's data must be kept and listed: %+v", kept)
	}
	for _, id := range []string{"carl", "..", "removed.bob", "removed.carl.20260101-000000.000", "%2e%2e%2fplaytrail.db"} {
		if code, _, _ := call(h, "DELETE", "/api/v1/users/removed/"+id, "", c, ""); code == 200 {
			t.Errorf("%q was accepted", id)
		}
	}
	_, _, carl := call(h, "POST", "/api/v1/login", `{"username":"carl","password":"some-password"}`, "", "")
	if code, _, _ := call(h, "DELETE", "/api/v1/users/removed/"+kept[0].ID, "", carl, ""); code != 403 {
		t.Fatalf("only the main user may erase: %d", code)
	}
	if code, b, _ := call(h, "DELETE", "/api/v1/users/removed/"+kept[0].ID, "", c, ""); code != 200 {
		t.Fatalf("erase kept data: %d %s", code, b)
	}
	if got := folders(); len(got) != 1 || got[0] != "carl" {
		t.Fatalf("left: %v", got)
	}
}
