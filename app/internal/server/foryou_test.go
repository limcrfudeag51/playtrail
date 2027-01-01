package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

// oldFavourites gives an environment in which 5 artists were played a lot, 2 years ago.
func oldFavourites(t *testing.T) *tenv {
	t.Helper()
	e := newEnv(t)
	e.login()
	at := time.Now().AddDate(-2, 0, 60).Unix()
	for i, name := range []string{"Harbour", "Lantern", "Stranger", "Winter", "Static"} {
		for n := range 12 {
			if _, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name + " One", Track: "Song", TS: at + int64(i*86400+n*240)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.srv.Changed()
	return e
}

func TestForYou(t *testing.T) {
	e := oldFavourites(t)
	get := func(q string) string {
		rr := e.do("GET", "/api/v1/foryou"+q, nil, nil)
		if rr.Code != 200 {
			t.Fatalf("%d %s", rr.Code, rr.Body)
		}
		return rr.Body.String()
	}
	first := get("")
	var out struct {
		Shelves []struct {
			ID    string
			Items []struct{ Title string }
		}
	}
	if err := json.Unmarshal([]byte(first), &out); err != nil || len(out.Shelves) != 2 || out.Shelves[0].ID != "albums" || len(out.Shelves[0].Items) != 5 || out.Shelves[1].ID != "tracks" {
		t.Fatalf("shelves: %v %s", err, first)
	}
	e.srv.Changed()
	if get("") != first {
		t.Error("another order on the same day")
	}
	if get("?turn=1") == first && get("?turn=2") == first {
		t.Error("the same order after asking for others")
	}
	if rr := e.do("GET", "/foryou", nil, nil); rr.Code != 200 {
		t.Errorf("the page: %d", rr.Code)
	}
	e.srv.Cfg.LoginGate, e.jar = false, nil // a public profile
	e.h = e.srv.Handler()
	if rr := e.do("GET", "/api/v1/home", nil, nil); rr.Code != 200 {
		t.Errorf("a visitor does not see Home: %d", rr.Code)
	}
	if rr := e.do("GET", "/api/v1/foryou", nil, nil); rr.Code != 401 {
		t.Errorf("a visitor sees it: %d", rr.Code)
	}
}

func TestAISuggestions(t *testing.T) {
	e := oldFavourites(t)
	e.srv.Cfg.AllowLocalNavidrome = true
	status, asked, auth, fail, rounds := 200, "", "", "", 0
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		asked, auth = string(b), r.Header.Get("Authorization")
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		rounds++
		w.WriteHeader(status)
		if fail != "" {
			io.WriteString(w, fail)
			return
		}
		list := `[{"artist":"harbour","album":"HARBOUR one","why":"known"},{"artist":"Harbour","album":"Two","why":"more"},{"artist":"Newcomer","album":"First","why":"close to Lantern"}]`
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": "Here you go:\n```json\n" + list + "\n```"}}}})
	}))
	defer ai.Close()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		return e.do(method, "/api/v1/"+path, strings.NewReader(body), map[string]string{"X-Playtrail": "1"})
	}

	if rr := call("POST", "foryou/ai", `{}`); rr.Code != 409 || asked != "" {
		t.Fatalf("asked without a service: %d", rr.Code)
	}
	if rr := call("POST", "ai", `{"url":"ftp://x","model":"m"}`); rr.Code != 400 {
		t.Fatalf("a wrong address: %d", rr.Code)
	}
	rr := call("POST", "ai", `{"url":"`+ai.URL+`/v1/","key":"s3cret","model":"m"}`)
	if rr.Code != 200 || strings.Contains(rr.Body.String(), "s3cret") || !strings.Contains(rr.Body.String(), `"hasKey":true`) {
		t.Fatalf("saving: %d %s", rr.Code, rr.Body)
	}
	if rr = call("POST", "foryou/ai", `{"lang":"Dutch"}`); rr.Code != 200 {
		t.Fatalf("asking: %d %s", rr.Code, rr.Body)
	}
	if auth != "Bearer s3cret" || !strings.Contains(asked, "Lantern") || !strings.Contains(asked, "Dutch") || strings.Contains(asked, "Song") {
		t.Errorf("sent %q with %q", asked, auth)
	}
	if rounds != aiRounds || !strings.Contains(asked, "I know these already: harbour - HARBOUR one.") {
		t.Errorf("asked %d times, the last time %q", rounds, asked)
	}
	var got struct{ Items []newPick }
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil || len(got.Items) != 2 || got.Items[0].Artist != "Newcomer" || got.Items[1].Album != "Two" {
		t.Errorf("new artists first, without what you have: %v %s", err, rr.Body)
	}
	if rr = call("GET", "foryou", ""); !strings.Contains(rr.Body.String(), "Newcomer") {
		t.Error("the answer is not kept")
	}

	call("POST", "ai", `{"url":"`+ai.URL+`/v1","model":"m2"}`)
	if got, _ := e.srv.aiService(); got != (aiService{ai.URL + "/v1", "m2", "s3cret"}) {
		t.Errorf("another model must keep the key: %v", got)
	}
	status = 401
	if rr = call("POST", "foryou/ai", `{}`); rr.Code != 502 || !strings.Contains(rr.Body.String(), "does not accept this key") {
		t.Errorf("a wrong key: %d %s", rr.Code, rr.Body)
	}
	status, fail = 400, `[{"error":{"code":400,"message":"API key not valid. Please pass a valid API key."}}]` // Gemini
	if rr = call("POST", "foryou/ai", `{}`); !strings.Contains(rr.Body.String(), "does not accept this key") {
		t.Errorf("a wrong key at Gemini: %s", rr.Body)
	}
	for _, path := range []string{"ai", "privacy", "foryou", "me"} {
		if rr = call("GET", path, ""); strings.Contains(rr.Body.String(), "s3cret") {
			t.Errorf("the key is in %s", path)
		}
	}
	call("POST", "ai", `{"url":"http://192.0.2.1","model":"m"}`) // the saved key stays behind
	if e.st.Setting(aiKey, "") != "" {
		t.Error("the key went along to another address")
	}
	call("POST", "privacy", `{"service":"ai","on":false}`)
	if rr = call("POST", "foryou/ai", `{}`); rr.Code != 409 {
		t.Errorf("switched off in Privacy: %d", rr.Code)
	}
	call("DELETE", "ai", "")
	if rr = call("GET", "foryou", ""); strings.Contains(rr.Body.String(), "Newcomer") || strings.Contains(rr.Body.String(), `"set":true`) {
		t.Errorf("after disconnecting: %s", rr.Body)
	}
}
