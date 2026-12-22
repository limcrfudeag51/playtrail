package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTOTPVectors(t *testing.T) { // RFC 6238, appendix B, the last six digits
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037"} {
		if got := totpAt([]byte("12345678901234567890"), at/totpStep); got != want {
			t.Errorf("%d: %s, want %s", at, got, want)
		}
	}
}

func TestTwoStepLogin(t *testing.T) {
	t.Parallel()
	dir, clock := t.TempDir(), totpNow()
	totpNow = func() int64 { return clock } // or a code could change halfway
	defer func() { totpNow = func() int64 { return time.Now().Unix() / totpStep } }()
	h := newHub(t, dir)
	defer func() { h.Close() }()
	login := func(user, pw, code string) (int, string, string) {
		b, _ := json.Marshal(map[string]string{"username": user, "password": pw, "code": code})
		return call(h, "POST", "/api/v1/login", string(b), "", "")
	}
	post := func(path, cookie, body string) (int, map[string]any) {
		status, b, _ := call(h, "POST", "/api/v1/2fa/"+path, body, cookie, "")
		var out map[string]any
		json.Unmarshal([]byte(b), &out)
		return status, out
	}
	_, _, admin := login("", "main-password", "")
	call(h, "POST", "/api/v1/users", `{"name":"anna","password":"anna-password"}`, admin, "")
	_, _, anna := login("anna", "anna-password", "")
	_, _, annaPhone := login("anna", "anna-password", "")

	if s, _ := post("setup", anna, `{"password":"nope"}`); s != 403 {
		t.Fatalf("setup without the password: %d", s)
	}
	_, out := post("setup", anna, `{"password":"anna-password"}`)
	secret, err := b32.DecodeString(out["secret"].(string))
	if err != nil || len(secret) != 20 || !strings.HasPrefix(out["link"].(string), "otpauth://totp/Playtrail:anna@example.com?secret=") || out["qr"] == "" {
		t.Fatalf("setup: %v", out)
	}
	fresh := func() { h.main.srv.St.DB.Exec(`UPDATE twofactor SET step=0`) } // as if some time went by
	code := func(d int64) string { return totpAt(secret, clock+d) }
	if s, _, _ := login("anna", "anna-password", ""); s != 200 {
		t.Fatalf("an unfinished setup must not lock anyone out: %d", s)
	}
	if s, _ := post("prove", anna, `{"code":"000000"}`); s != 403 {
		t.Fatalf("switched on with a wrong code: %d", s)
	}
	if s, _ := post("on", anna, ``); s != 409 {
		t.Fatalf("switched on without a code from the app: %d", s)
	}
	s, out := post("prove", anna, `{"code":"`+code(-1)+`"}`)
	codes, _ := out["codes"].([]any)
	if s, _, _ := login("anna", "anna-password", ""); s != 200 {
		t.Fatalf("whoever leaves before saving the recovery codes must not be locked out: %d", s)
	}
	if s, _ := post("on", anna, ``); s != 200 {
		t.Fatalf("on: %d", s)
	}
	if s, _ := post("on", anna, ``); s != 200 {
		t.Fatalf("on again, when the first answer got lost: %d", s)
	}
	if s != 200 || len(codes) != recoveryCodes {
		t.Fatalf("on: %d %v", s, out)
	}
	if s, _, _ := call(h, "GET", "/api/v1/tokens", "", annaPhone, ""); s != 401 {
		t.Fatalf("other devices must log in again, with a code: %d", s)
	}
	if s, _, _ := call(h, "GET", "/api/v1/tokens", "", anna, ""); s != 200 {
		t.Fatalf("this device stays logged in: %d", s)
	}
	h.Close()
	h = newHub(t, dir) // it is still on after a restart

	expect := func(what string, want int, user, pw, code string) string {
		t.Helper()
		s, b, _ := login(user, pw, code)
		if s != want {
			t.Fatalf("%s: %d %s, want %d", what, s, b, want)
		}
		return b
	}
	if b := expect("no code", 401, "anna", "anna-password", ""); !strings.Contains(b, `"need":"code"`) {
		t.Fatalf("the app must know that a code is needed: %s", b)
	}
	if b := expect("wrong password", 401, "anna", "nope-password", code(0)); strings.Contains(b, "need") {
		t.Fatalf("a wrong password must not get to the second step: %s", b)
	}
	expect("the code that switched it on", 401, "anna", "anna-password", code(-1))
	expect("a good code", 200, "anna", "anna-password", " "+code(0)[:3]+" "+code(0)[3:])
	expect("the same code again", 401, "anna", "anna-password", code(0))
	expect("the next code, for a clock that is off", 200, "anna", "anna-password", code(1))
	fresh()
	expect("a code far off", 401, "anna", "anna-password", code(5))
	expect("the code behind the password", 200, "anna", "anna-password"+code(0), "")
	expect("a wrong code behind the password", 401, "anna", "anna-password"+"000000", "")
	expect("digits behind a password without two-step login", 401, "", "main-password123456", "")
	expect("the main user is not affected", 200, "", "main-password", "")
	rec := codes[3].(string)
	expect("a recovery code", 200, "anna", "anna-password", strings.ToLower(rec))
	expect("the same recovery code", 401, "anna", "anna-password", rec)

	// an API key needs no code
	_, b, _ := call(h, "POST", "/api/v1/tokens", `{"label":"x"}`, anna, "")
	var tok struct{ Token string }
	json.Unmarshal([]byte(b), &tok)
	if s, _, _ := call(h, "GET", "/1/validate-token", "", "", tok.Token); s != 200 {
		t.Fatalf("API key: %d", s)
	}

	// ten wrong codes in an hour is the end, also for a good one; the other accounts go on
	h.codeLimit.forget("anna")
	for range 10 {
		expect("guessing", 401, "anna", "anna-password", "111111")
	}
	fresh()
	expect("after too many", 429, "anna", "anna-password", code(0))
	expect("a recovery code still works then, read from paper", 200, "anna", "anna-password", " "+strings.NewReplacer("O", "0", "I", "1", "B", "8", "-", " – ").Replace(codes[5].(string)))
	expect("the main user after that", 200, "", "main-password", "")
	h.codeLimit.forget("anna")

	fresh()
	if s, _ := post("codes", anna, `{"password":"anna-password","code":"`+code(0)+`"}`); s != 200 {
		t.Fatalf("new recovery codes: %d", s)
	}
	expect("an old recovery code", 401, "anna", "anna-password", codes[4].(string))
	if s, _ := post("off", anna, `{"password":"anna-password","code":""}`); s != 403 {
		t.Fatalf("switched off without a code: %d", s)
	}
	if s, _ := post("setup", anna, `{"password":"anna-password"}`); s != 409 {
		t.Fatalf("a new setup while it is on would lock the owner out: %d", s)
	}
	if _, b, _ := call(h, "GET", "/api/v1/users", "", admin, ""); !strings.Contains(b, `"twofactor":["anna"]`) {
		t.Fatalf("the main user cannot see it: %s", b)
	}
	if s, _, _ := call(h, "DELETE", "/api/v1/2fa/anna", "", anna, ""); s != 403 {
		t.Fatalf("only the main user can switch it off for someone else: %d", s)
	}
	call(h, "DELETE", "/api/v1/2fa/anna", "", admin, "")
	expect("after the main user helped", 200, "anna", "anna-password", "")

	// a new user with the name of a removed one starts without it
	_, out = post("setup", anna, `{"password":"anna-password"}`)
	secret, _ = b32.DecodeString(out["secret"].(string))
	post("prove", anna, `{"code":"`+code(0)+`"}`)
	if s, _ := post("on", anna, ``); s != 200 {
		t.Fatalf("on again: %d", s)
	}
	if s, _ := post("off", anna, `{"password":"anna-password","code":"`+code(1)+`"}`); s != 200 {
		t.Fatalf("off: %d", s)
	}
	_, out = post("setup", anna, `{"password":"anna-password"}`)
	secret, _ = b32.DecodeString(out["secret"].(string))
	post("prove", anna, `{"code":"`+code(0)+`"}`)
	post("on", anna, ``)
	call(h, "DELETE", "/api/v1/users/anna?data=erase", "", admin, "")
	call(h, "POST", "/api/v1/users", `{"name":"anna","password":"other-password"}`, admin, "")
	expect("a new anna", 200, "anna", "other-password", "")

	// the main user can have it too, and gets back in with the command on the server
	_, out = post("setup", admin, `{"password":"main-password"}`)
	secret, _ = b32.DecodeString(out["secret"].(string))
	post("prove", admin, `{"code":"`+code(0)+`"}`)
	if s, _ := post("on", admin, ``); s != 200 {
		t.Fatalf("main user on: %d", s)
	}
	expect("main user without a code", 401, "admin", "main-password", "")
	if was, err := ResetTwoFactor(h.main.srv.St, ""); !was || err != nil {
		t.Fatalf("reset: %v %v", was, err)
	}
	expect("main user after the reset", 200, "admin", "main-password", "")

	// without a command line: a setting on the server does the same, and while it is there nobody can start a new setup
	_, _, admin = login("", "main-password", "")
	_, out = post("setup", admin, `{"password":"main-password"}`)
	secret, _ = b32.DecodeString(out["secret"].(string))
	post("prove", admin, `{"code":"`+code(0)+`"}`)
	post("on", admin, ``)
	expect("on once more", 401, "admin", "main-password", "")
	h.Close()
	cfg := h.main.srv.Cfg
	cfg.ResetTwoFactor = true
	h, err = NewHub(cfg, h.start)
	if err != nil {
		t.Fatal(err)
	}
	_, _, admin = login("admin", "main-password", "")
	if s, _ := post("setup", admin, `{"password":"main-password"}`); admin == "" || s != 409 {
		t.Fatalf("with PLAYTRAIL_RESET_2FA: %q %d", admin, s)
	}
}

// Only wrong tries count for the limit per address: a household behind one proxy logs in from the same one, and two-step
// login asks twice.
func TestGoodLoginsAreNotLimited(t *testing.T) {
	t.Parallel()
	h := newHub(t, t.TempDir())
	defer h.Close()
	h.main.srv.loginLimit.max = 3
	login := func(pw string) int {
		s, _, _ := call(h, "POST", "/api/v1/login", `{"password":"`+pw+`"}`, "", "")
		return s
	}
	for i := range 10 {
		if s := login("main-password"); s != 200 {
			t.Fatalf("good login %d: %d", i+1, s)
		}
	}
	for range 3 {
		login("wrong-password")
		if s := login("main-password"); s != 200 && s != 429 {
			t.Fatal(s)
		}
	}
	if s := login("wrong-password"); s != 429 {
		t.Fatalf("good logins in between must not make room for guessing: %d", s)
	}
}
