package server

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func TestDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.1 Mobile/15E148 Safari/604.1":    "Safari|iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":                      "Chrome|Mac",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":              "Edge|Windows",
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                                                                     "Firefox|Linux",
		"Mozilla/5.0 (Linux; Android 16; Pixel 9; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/140.0.0.0 Mobile Safari/537.36":      "Playtrail app|Android",
		"Dalvik/2.1.0 (Linux; U; Android 16; Pixel 9 Build/BP1A)":                                                                                    "Playtrail app|Android",
		"Mozilla/5.0 (Linux; Android 16; SM-S931B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36": "Samsung Internet|Android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0.0.0 Mobile/15E148 Safari/604.1": "Chrome|iPhone",
		"Playtrail/1 CFNetwork/3826.500 Darwin/25.0.0":                                                                                               "Playtrail app|iPhone",
		"curl/8.9.1": "curl|",
		"":           "|",
		"<script>x":  "|",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%q -> %q, want %q", ua, got, want)
		}
	}
}

func TestLoggedInDevices(t *testing.T) {
	e := newEnv(t)
	from := func(ua string) *http.Cookie {
		t.Helper()
		e.jar = nil
		rr := e.do("POST", "/api/v1/login", strings.NewReader(`{"password":"test-password"}`), map[string]string{"X-Playtrail": "1", "User-Agent": ua})
		if rr.Code != 200 {
			t.Fatalf("login: %d", rr.Code)
		}
		return rr.Result().Cookies()[0]
	}
	phone, laptop, other := from("Mozilla/5.0 (iPhone) Safari/604"), from("Mozilla/5.0 (Macintosh) Firefox/140"), from("curl/8")
	type dev struct {
		ID, Created, Seen int64
		Browser, System   string
		This              bool
	}
	list := func(as *http.Cookie) (int, []dev) {
		e.jar = as
		rr := e.do("GET", "/api/v1/sessions", nil, nil)
		var out []dev
		json.Unmarshal(rr.Body.Bytes(), &out)
		return rr.Code, out
	}
	_, devs := list(laptop)
	if len(devs) != 3 || !devs[0].This { // this device first
		t.Fatalf("%+v", devs)
	}
	var phoneID int64
	for _, d := range devs {
		if d.This != (d.Browser == "Firefox") || d.Created == 0 || d.Seen == 0 {
			t.Errorf("%+v", d)
		}
		if d.System == "iPhone" {
			phoneID = d.ID
		}
	}
	w := map[string]string{"X-Playtrail": "1"}
	right := func() io.Reader { return strings.NewReader(`{"password":"test-password"}`) }
	for _, path := range []string{"/api/v1/sessions/" + strconv.FormatInt(phoneID, 10), "/api/v1/sessions"} { // not without the password
		if rr := e.do("DELETE", path, strings.NewReader(`{"password":"wrong"}`), w); rr.Code != 403 {
			t.Fatalf("%s with a wrong password: %d", path, rr.Code)
		}
		if rr := e.do("DELETE", path, nil, w); rr.Code == 200 {
			t.Fatalf("%s without a password: %d", path, rr.Code)
		}
	}
	if code, _ := list(phone); code != 200 {
		t.Fatalf("the phone must stay logged in: %d", code)
	}
	e.jar = laptop
	if rr := e.do("DELETE", "/api/v1/sessions/"+strconv.FormatInt(phoneID, 10), right(), w); rr.Code != 200 {
		t.Fatalf("log out one: %d", rr.Code)
	}
	if code, _ := list(phone); code != 401 {
		t.Fatalf("the phone is still logged in: %d", code)
	}
	if code, _ := list(other); code != 200 {
		t.Fatalf("the others must stay: %d", code)
	}
	e.jar = laptop
	e.do("DELETE", "/api/v1/sessions", right(), w)
	if code, _ := list(other); code != 401 {
		t.Fatalf("log out all others: %d", code)
	}
	if code, devs := list(laptop); code != 200 || len(devs) != 1 {
		t.Fatalf("this device must stay: %d %+v", code, devs)
	}
	e.srv.Wait()
}

// A database of 0.5 knows only the id and the end of a session; its logins keep working and get a name when they are used.
func TestOldSessionsKeepWorking(t *testing.T) {
	p := filepath.Join(t.TempDir(), "playtrail.db")
	db, err := sql.Open("sqlite", "file:"+p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE sessions (id TEXT PRIMARY KEY, expires INTEGER NOT NULL); INSERT INTO sessions VALUES(?,99999999999)`, hashToken("old")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // opening twice must not add the columns twice
		st, err := store.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
	e := newEnv(t)
	if e.st.DB.Close() != nil {
		t.Fatal("close")
	}
	if e.srv.St, err = store.Open(p); err != nil {
		t.Fatal(err)
	}
	defer e.srv.St.Close()
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: "old"})
	r.Header.Set("User-Agent", "Mozilla/5.0 (iPad) Safari/604")
	if !e.srv.authed(r) {
		t.Fatal("the old login no longer works")
	}
	e.srv.Wait()
	var device string
	var seen int64
	e.srv.St.DB.QueryRow(`SELECT device,seen FROM sessions`).Scan(&device, &seen)
	if device != "Safari|iPad" || seen == 0 {
		t.Fatalf("device %q, seen %d", device, seen)
	}
}
