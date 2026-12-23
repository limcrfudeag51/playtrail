package server

import (
	"encoding/json"
	"strings"
	"testing"
)

// The profile name is only what the app shows: logging in and the other accounts do not notice it.
func TestProfileName(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	_, _, admin := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	if code, _, _ := call(h, "POST", "/api/v1/users", `{"name":"bob","password":"bob-password-1"}`, admin, ""); code != 200 {
		t.Fatalf("adding bob: %d", code)
	}
	me := func(cookie string) map[string]any {
		_, body, _ := call(h, "GET", "/api/v1/me", "", cookie, "")
		var out map[string]any
		_ = json.Unmarshal([]byte(body), &out)
		return out
	}
	set := func(cookie, name string) int {
		b, _ := json.Marshal(map[string]string{"name": name})
		code, _, _ := call(h, "POST", "/api/v1/profile", string(b), cookie, "")
		return code
	}
	login := me(admin)["username"]
	if code := set("", "Eve"); code != 401 {
		t.Fatalf("without login: %d, want 401", code)
	}
	if code := set(admin, "  Zoë   de Vries "); code != 200 || me(admin)["name"] != "Zoë de Vries" || me(admin)["username"] != login {
		t.Fatalf("name: %d %v", code, me(admin))
	}
	for _, bad := range []string{strings.Repeat("é", 41), "a\x00b"} {
		if code := set(admin, bad); code != 400 || me(admin)["name"] != "Zoë de Vries" {
			t.Fatalf("%q: %d %v", bad, code, me(admin)["name"])
		}
	}
	if code := set(admin, strings.Repeat("é", 40)); code != 200 {
		t.Fatalf("40 characters: %d", code)
	}
	if name := me("")["name"]; name != "" {
		t.Fatalf("logged out, /me shows the name %v", name)
	}
	_, _, bob := call(h, "POST", "/api/v1/login", `{"username":"bob","password":"bob-password-1"}`, "", "")
	if m := me(bob); m["name"] != "" || m["username"] != "bob" {
		t.Fatalf("bob: %v", m)
	}
	// Choosing the login name of someone else changes nothing about who logs in as whom.
	if code := set(admin, "bob"); code != 200 {
		t.Fatalf("same name as another account: %d", code)
	}
	if code, _, c := call(h, "POST", "/api/v1/login", `{"username":"bob","password":"bob-password-1"}`, "", ""); code != 200 || me(c)["admin"] == true {
		t.Fatalf("bob logs in: %d %v", code, me(c))
	}
	if code := set(admin, " "); code != 200 || me(admin)["name"] != "" {
		t.Fatalf("empty goes back to the login name: %d %v", code, me(admin)["name"])
	}
}
