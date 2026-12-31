package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"time"

	"playtrail/internal/qr"
	"playtrail/internal/store"
)

// Two-step login: after the password also a code from an authenticator app (TOTP, RFC 6238: SHA-1, 6 digits, 30 seconds,
// which is what every app understands), or one of ten recovery codes. It lives next to the passwords in the main user's
// database, under the same name ("" is the main user), and never in a backup.
//
// API keys are not affected: a player cannot type a code, and a key can only send and read listens.
//
// Nobody may get locked out by it: it only starts once the recovery codes were seen, wrong codes never block a recovery
// code, and whoever runs the server can switch it off (playtrail reset-2fa, or PLAYTRAIL_RESET_2FA=true).

const (
	totpStep      = 30
	recoveryCodes = 10
)

// twoFactorHere is false for the server inside the Android app: nobody can run a command there, so a lost phone app would
// mean a lost history. A phone that is linked to a server uses the two-step login of that server.
var twoFactorHere = runtime.GOOS != "android"

// totpNow is the current step; tests stop the clock.
var totpNow = func() int64 { return time.Now().Unix() / totpStep }

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpAt(secret []byte, step int64) string {
	m := hmac.New(sha1.New, secret)
	_ = binary.Write(m, binary.BigEndian, step)
	sum := m.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1_000_000)
}

// account is the name under which this user's password is kept.
func (s *Server) account() string {
	if s.isAdmin() {
		return ""
	}
	return s.Cfg.Username
}

func (h *Hub) twoFactorOn(name string) (bool, error) {
	if !twoFactorHere {
		return false, nil
	}
	var n int
	err := h.main.srv.St.DB.QueryRow(`SELECT count(*) FROM twofactor WHERE name=? AND active=1`, name).Scan(&n)
	return n > 0, err
}

// totpOK checks a code from the app and uses up its moment, so a code that was seen cannot be used again. The code
// before and the one after count as well, for a clock that is a little off.
func (h *Hub) totpOK(name, code string) (bool, error) {
	db, enc := h.main.srv.St.DB, ""
	if err := db.QueryRow(`SELECT secret FROM twofactor WHERE name=?`, name).Scan(&enc); err != nil {
		if errors.Is(err, sql.ErrNoRows) { // switched on without a setup
			err = nil
		}
		return false, err
	}
	secret, err := b32.DecodeString(enc)
	if err != nil {
		return false, err
	}
	now := totpNow()
	for step := now - 1; step <= now+1; step++ {
		if subtle.ConstantTimeCompare([]byte(totpAt(secret, step)), []byte(code)) == 1 {
			res, err := db.Exec(`UPDATE twofactor SET step=? WHERE name=? AND step<?`, step, name, step)
			if err != nil {
				return false, err
			}
			n, _ := res.RowsAffected()
			return n == 1, nil
		}
	}
	return false, nil
}

var sixDigits = regexp.MustCompile(`^\d{6}$`)

// Recovery codes have no 0, 1, 8 or 9, so a digit that was read wrong from paper can only be one letter.
var misread = strings.NewReplacer("0", "O", "1", "I", "8", "B")

// checkCode accepts a code from the app or a recovery code, however it was typed. Either works once. It returns the
// status for the answer, 200 when the code is right, and what to tell the user.
func (h *Hub) checkCode(name, code string) (int, string) {
	code = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1 // spaces and dashes of any kind
	}, strings.ToUpper(code))
	ok, err := false, error(nil)
	if sixDigits.MatchString(code) {
		// per account, not per address: whoever gets here knows the password and may try from many places
		if !h.codeLimit.allow(name) {
			return 429, "Too many wrong codes. Try again in an hour, or use a recovery code"
		}
		if ok, err = h.totpOK(name, code); ok {
			h.codeLimit.forget(name)
		}
	} else { // not limited: far too long to guess, and it has to work when someone else used up the tries
		var res sql.Result
		if res, err = h.main.srv.St.DB.Exec(`DELETE FROM recovery_codes WHERE name=? AND hash=?`, name, hashToken(misread.Replace(code))); err == nil {
			n, _ := res.RowsAffected()
			ok = n == 1
		}
	}
	if err != nil {
		h.main.srv.Log.Error("two-step login", "err", err)
		return 500, "Something went wrong"
	}
	if !ok {
		return 401, "That code is not right. Wait for the next one and try again"
	}
	return 200, ""
}

// wrongCode answers a code that is not right, with the time here: the page sees from that whether the clock is the problem.
func wrongCode(w http.ResponseWriter, status int, msg, need string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "code": status, "need": need, "now": time.Now().Unix()})
}

// newRecoveryCodes replaces the recovery codes and returns the new ones, the only time they can be read.
func (h *Hub) newRecoveryCodes(name string) ([]string, error) {
	tx, err := h.main.srv.St.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM recovery_codes WHERE name=?`, name); err != nil {
		return nil, err
	}
	out := make([]string, recoveryCodes)
	for i := range out {
		c := randBase32(10)
		if _, err := tx.Exec(`INSERT INTO recovery_codes(name,hash) VALUES(?,?)`, name, hashToken(c)); err != nil {
			return nil, err
		}
		out[i] = c[:5] + "-" + c[5:]
	}
	return out, tx.Commit()
}

func randBase32(chars int) string {
	b := make([]byte, chars*5/8+1)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no entropy: cannot safely continue
	}
	return b32.EncodeToString(b)[:chars]
}

// ResetTwoFactor switches two-step login off without a code: for someone who lost their phone and recovery codes.
// name "" is the main user. It reports whether it was on.
func ResetTwoFactor(st *store.Store, name string) (bool, error) {
	res, err := st.DB.Exec(`DELETE FROM twofactor WHERE name=?`, name)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	_, err = st.DB.Exec(`DELETE FROM recovery_codes WHERE name=?`, name)
	return n > 0, err
}

// ---- login ----

// passwordStep checks the password of a login. A client without a field for the code (the phone app, an older app) can
// send the code right behind the password; code then returns it.
func (h *Hub) passwordStep(who *Server, pw, given string) (ok bool, code string) {
	if h.passwordOK(who, pw) {
		return true, given
	}
	if cut := len(pw) - 6; given == "" && cut > 0 && sixDigits.MatchString(pw[cut:]) && h.passwordOK(who, pw[:cut]) {
		if on, err := h.twoFactorOn(who.account()); err == nil && on { // without two-step login it is just a wrong password
			return true, pw[cut:]
		}
	}
	return false, ""
}

// codeStep checks the second step. It answers the request itself and returns false when the login ends here.
func (h *Hub) codeStep(w http.ResponseWriter, r *http.Request, who *Server, code string) bool {
	name := who.account()
	on, err := h.twoFactorOn(name)
	if err != nil {
		who.Log.Error("two-step login", "err", err)
		jsonErr(w, 500, "Login failed")
		return false
	}
	if !on {
		return true
	}
	if strings.TrimSpace(code) == "" {
		wrongCode(w, 401, "Enter the code from your authenticator app", "code")
		return false
	}
	status, msg := h.checkCode(name, code)
	if status != 200 {
		who.Log.Warn("wrong login code", "ip", who.clientIP(r), "status", status)
		wrongCode(w, status, msg, "code")
	}
	return status == 200
}

// ---- settings ----

func (s *Server) getTwoFactor(w http.ResponseWriter, _ *http.Request) {
	if s.hub == nil {
		jsonErr(w, 400, "This is not possible")
		return
	}
	on, err := s.hub.twoFactorOn(s.account())
	var left int
	if err == nil && on {
		err = s.hub.main.srv.St.DB.QueryRow(`SELECT count(*) FROM recovery_codes WHERE name=?`, s.account()).Scan(&left)
	}
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, map[string]any{"on": on, "codes": left, "possible": twoFactorHere})
}

// confirmed checks the password, and with needCode a login code, before something about the login changes. It answers itself when that fails.
func (s *Server) confirmed(w http.ResponseWriter, r *http.Request, pw, code string, needCode bool) bool {
	if s.hub == nil {
		jsonErr(w, 400, "This is not possible")
		return false
	}
	if !s.knowsPassword(w, r, pw) {
		return false
	}
	if needCode {
		if status, msg := s.hub.checkCode(s.account(), code); status != 200 {
			if status == 401 {
				status = 403 // the app takes 401 as logged out
			}
			wrongCode(w, status, msg, "")
			return false
		}
	}
	s.loginLimit.undo(s.clientIP(r))
	return true
}

// knowsPassword checks the password of whoever is logged in, as often as a login may be tried. It answers itself when that fails.
func (s *Server) knowsPassword(w http.ResponseWriter, r *http.Request, pw string) bool {
	if !s.loginLimit.allow(s.clientIP(r)) {
		jsonErr(w, 429, "Too many attempts, try again in a minute")
		return false
	}
	ok := false
	if s.hub == nil {
		ok = s.mainPasswordOK(pw)
	} else {
		ok = s.hub.passwordOK(s, pw)
	}
	if !ok {
		jsonErr(w, 403, "Your current password is wrong") // not 401: the app takes that as logged out
	}
	return ok
}

// setupTwoFactor makes a new secret and shows it once. Nothing changes until startTwoFactor gets a code that fits it.
func (s *Server) setupTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !twoFactorHere {
		jsonErr(w, 400, "This is not possible")
		return
	}
	if s.Cfg.ResetTwoFactor && s.isAdmin() { // it would be gone after the next restart
		jsonErr(w, 409, "Remove PLAYTRAIL_RESET_2FA from the server first and restart Playtrail")
		return
	}
	if !decode(w, r, &in) || !s.confirmed(w, r, in.Password, "", false) {
		return
	}
	name, secret := s.account(), randBase32(32)
	res, err := s.hub.main.srv.St.DB.Exec(`INSERT INTO twofactor(name,secret) VALUES(?,?)
		ON CONFLICT(name) DO UPDATE SET secret=excluded.secret, step=0, active=0 WHERE active<>1`, name, secret)
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		jsonErr(w, 409, "Two-step login is already on")
		return
	}
	// with the server in the name: some apps replace the code of another Playtrail that has the same name
	label := "Playtrail:" + s.username()
	if u, err := url.Parse("//" + r.Host); err == nil && u.Hostname() != "" && len(u.Hostname()) <= 40 {
		label += "@" + u.Hostname()
	}
	link := "otpauth://totp/" + url.PathEscape(label) + "?secret=" + secret + "&issuer=Playtrail"
	out := map[string]any{"secret": secret, "link": link}
	if code, err := qr.Encode(link); err == nil { // too long a name: type the secret instead
		var p strings.Builder
		for y, row := range code {
			for x, on := range row {
				if on {
					fmt.Fprintf(&p, "M%d %dh1v1h-1z", x, y)
				}
			}
		}
		out["qr"], out["size"] = p.String(), len(code)
	}
	jsonOK(w, out)
}

// proveTwoFactor checks a first code, which proves that the app has the secret, and gives the recovery codes. It is still
// off then (active=2): whoever closes the page now without saving the codes is not locked out later.
func (s *Server) proveTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if !decode(w, r, &in) {
		return
	}
	if s.hub == nil {
		jsonErr(w, 400, "This is not possible")
		return
	}
	name, db := s.account(), s.hub.main.srv.St.DB
	if on, err := s.hub.twoFactorOn(name); err != nil || on {
		jsonErr(w, 409, "Two-step login is already on")
		return
	}
	if code := strings.ReplaceAll(in.Code, " ", ""); !sixDigits.MatchString(code) { // a recovery code proves nothing about the app
		wrongCode(w, 403, "That code is not right. Wait for the next one and try again", "")
		return
	} else if status, msg := s.hub.checkCode(name, code); status != 200 {
		if status == 401 {
			status = 403
		}
		wrongCode(w, status, msg, "")
		return
	}
	codes, err := s.hub.newRecoveryCodes(name)
	if err == nil {
		_, err = db.Exec(`UPDATE twofactor SET active=2 WHERE name=?`, name)
	}
	if err != nil {
		s.Log.Error("two-step login", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"codes": codes})
}

// startTwoFactor switches it on, once the user has the recovery codes, and logs out every other device.
func (s *Server) startTwoFactor(w http.ResponseWriter, r *http.Request) {
	if s.hub == nil {
		jsonErr(w, 400, "This is not possible")
		return
	}
	res, err := s.hub.main.srv.St.DB.Exec(`UPDATE twofactor SET active=1 WHERE name=? AND active=2`, s.account())
	if err != nil {
		s.Log.Error("two-step login", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if _, err := s.St.DB.Exec(`DELETE FROM sessions WHERE id<>?`, sessionID(r)); err != nil {
			s.Log.Error("two-step login: logging out the other devices", "err", err)
		}
	} else if on, err := s.hub.twoFactorOn(s.account()); err != nil || !on { // on already: the answer to the first try got lost
		jsonErr(w, 409, "Start again: the setup was not finished")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) renewRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !decode(w, r, &in) || !s.confirmed(w, r, in.Password, in.Code, true) {
		return
	}
	codes, err := s.hub.newRecoveryCodes(s.account())
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"codes": codes})
}

func (s *Server) stopTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password, Code string }
	if !decode(w, r, &in) || !s.confirmed(w, r, in.Password, in.Code, true) {
		return
	}
	if _, err := ResetTwoFactor(s.hub.main.srv.St, s.account()); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// resetUserTwoFactor lets the main user help someone who lost their phone and codes.
func (s *Server) resetUserTwoFactor(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.hub.mu.RLock()
	_, known := s.hub.users[name]
	s.hub.mu.RUnlock()
	if !known {
		jsonErr(w, 404, "Not found")
		return
	}
	if _, err := ResetTwoFactor(s.St, name); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}
