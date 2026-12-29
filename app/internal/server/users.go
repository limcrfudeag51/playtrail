package server

import (
	"cmp"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Hub gives every user a Server with a database of their own; the login or API key of a request decides which
// one answers. The main user (the one with PLAYTRAIL_PASSWORD) is the admin and can add and remove the others.
type Hub struct {
	main   *member
	start  func(Config) (*Server, func(), error) // opens a user's data and background jobs; the func stops them
	editMu sync.Mutex                            // one add or remove at a time
	mu     sync.RWMutex
	users  map[string]*member

	codeLimit *limiter   // wrong codes of two-step login, per account
	oidc      *oidcLogin // single sign-on, nil without
}

type member struct {
	srv  *Server
	h    http.Handler
	stop func()
	reqs sync.WaitGroup // requests being answered
}

// close waits a moment for running requests, then stops the user's jobs and closes the database.
func (m *member) close() {
	done := make(chan struct{})
	go func() { m.reqs.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	m.stop()
}

// userName is also a folder name, so nothing but these characters.
var userName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

func cleanName(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// NewHub starts the main user and everyone added earlier.
func NewHub(cfg Config, start func(Config) (*Server, func(), error)) (*Hub, error) {
	h := &Hub{start: start, users: map[string]*member{}, codeLimit: &limiter{hits: map[string][]time.Time{}, max: 10, window: time.Hour}, oidc: newOIDC(cfg.OIDC)}
	srv, stop, err := start(cfg)
	if err != nil {
		return nil, err
	}
	srv.hub = h
	h.main = &member{srv: srv, h: srv.Handler(), stop: stop}
	err = h.keepMainPassword()
	if err == nil && cfg.ResetTwoFactor { // for whoever cannot run a command on the server
		var was bool
		if was, err = ResetTwoFactor(srv.St, ""); was {
			srv.Log.Warn("two-step login of the main user was switched off by PLAYTRAIL_RESET_2FA; remove that setting now")
		}
	}
	var names []string
	if err == nil {
		names, err = h.names()
	}
	for _, n := range names {
		if err == nil {
			err = h.open(n)
		}
	}
	if err != nil {
		h.Close()
		return nil, err
	}
	return h, nil
}

// keepMainPassword stores a hash of PLAYTRAIL_PASSWORD under the empty name; when it changed, old logins end.
func (h *Hub) keepMainPassword() error {
	db, pw, stored := h.main.srv.St.DB, h.main.srv.Cfg.Password, ""
	if err := db.QueryRow(`SELECT hash FROM users WHERE name=''`).Scan(&stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if verifyPassword(stored, pw) {
		return nil
	}
	if _, err := db.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	if err := h.dropLink(""); err != nil {
		return err
	}
	hash, err := hashPassword(pw)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT OR REPLACE INTO users(name,hash) VALUES('',?)`, hash)
	return err
}

func (h *Hub) names() ([]string, error) {
	rows, err := h.main.srv.St.DB.Query(`SELECT name FROM users WHERE name<>'' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (h *Hub) userDir(name string) string {
	return filepath.Join(h.main.srv.Cfg.DataDir, "users", name)
}

// open starts one added user. The relay, Navidrome and Jellyfin account from the environment belong to the main user only,
// and PLAYTRAIL_LOGIN_GATE=false makes only the main user's history public.
func (h *Hub) open(name string) error {
	cfg := h.main.srv.Cfg
	cfg.DataDir, cfg.Username, cfg.Password, cfg.LoginGate = h.userDir(name), name, "", true
	cfg.RelayURL, cfg.RelayToken, cfg.SubsonicURL, cfg.SubsonicParams = "", "", "", ""
	cfg.JellyfinURL, cfg.JellyfinKey = "", ""
	cfg.Barred = h.main.srv.offForAll // in the config, so it counts before the background jobs make their first request
	srv, stop, err := h.start(cfg)
	if err != nil {
		return err
	}
	srv.hub, srv.loginLimit = h, h.main.srv.loginLimit
	h.mu.Lock()
	h.users[name] = &member{srv: srv, h: srv.Handler(), stop: stop}
	h.mu.Unlock()
	return nil
}

// Close stops everyone's background jobs and closes the databases.
func (h *Hub) Close() {
	h.mu.RLock()
	var wg sync.WaitGroup
	for _, m := range h.users {
		wg.Go(m.close)
	}
	h.mu.RUnlock()
	wg.Go(h.main.close)
	wg.Wait()
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m := h.pick(r)
	defer m.reqs.Done()
	m.h.ServeHTTP(w, r)
}

// pick finds (and counts the request for; the caller calls reqs.Done) whose API key or session this is. Nobody's: the main user's server, which then asks for a login.
func (h *Hub) pick(r *http.Request) (found *member) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	defer func() { found.reqs.Add(1) }() // before the lock opens, so a removal waits for it
	for _, owns := range []func(*Server, *http.Request) bool{(*Server).hasToken, (*Server).authed} {
		if owns(h.main.srv, r) {
			return h.main
		}
		for _, m := range h.users {
			if owns(m.srv, r) {
				return m
			}
		}
	}
	return h.main
}

func (h *Hub) multi() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.users) > 0
}

// byName is who logs in under this name: nil when unknown. No name means the main user.
func (h *Hub) byName(name string) *Server {
	h.mu.RLock()
	defer h.mu.RUnlock()
	name = cleanName(name)
	if m := h.users[name]; m != nil {
		return m.srv
	}
	if name == "" || len(h.users) == 0 || name == cleanName(h.main.srv.username()) {
		return h.main.srv
	}
	return nil
}

func (s *Server) isAdmin() bool { return s.hub != nil && s.hub.main.srv == s }

func (s *Server) hasToken(r *http.Request) bool {
	t := bearer(r)
	var one int
	return t != "" && s.St.DB.QueryRow(`SELECT 1 FROM tokens WHERE hash=?`, hashToken(t)).Scan(&one) == nil
}

// passwordOK checks a login; it takes as long for an unknown user (nil) as for a known one.
func (h *Hub) passwordOK(s *Server, pw string) bool {
	stored := ""
	if s != nil {
		name := s.Cfg.Username
		if s == h.main.srv {
			name = ""
		}
		_ = h.main.srv.St.DB.QueryRow(`SELECT hash FROM users WHERE name=?`, name).Scan(&stored)
	}
	return verifyPassword(stored, pw)
}

const pbkdfRounds = 600_000

func derive(pw string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, pw, salt, pbkdfRounds, 32)
}

// hashPassword returns "salt$key", both base64.
func hashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := derive(pw, salt)
	if err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}

func verifyPassword(stored, pw string) bool {
	a, b, _ := strings.Cut(stored, "$")
	salt, err1 := base64.RawStdEncoding.DecodeString(a)
	want, err2 := base64.RawStdEncoding.DecodeString(b)
	got, err := derive(pw, salt) // also without a stored hash, so the answer takes just as long
	return err == nil && err1 == nil && err2 == nil && len(want) == 32 && subtle.ConstantTimeCompare(got, want) == 1
}

// ---- settings page: the admin manages users ----

func (s *Server) adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAdmin() {
			jsonErr(w, 403, "Only the main user can do this")
			return
		}
		h(w, r)
	}
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	names, err := s.hub.names()
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	secured := []string{} // who has two-step login on
	for _, n := range names {
		if on, err := s.hub.twoFactorOn(n); err == nil && on {
			secured = append(secured, n)
		}
	}
	jsonOK(w, map[string]any{"users": names, "removed": s.hub.removed(), "twofactor": secured})
}

// removedUser is the data of someone whose account is gone but whose folder was kept.
type removedUser struct {
	ID   string `json:"id"` // the folder
	Name string `json:"name"`
	At   int64  `json:"at"`
	Size int64  `json:"size"` // bytes
}

var removedDir = regexp.MustCompile(`^removed\.([a-z0-9][a-z0-9_-]{0,31})\.(\d{8}-\d{6}\.\d{3})$`)

func (h *Hub) removed() []removedUser {
	out := []removedUser{}
	dirs, _ := os.ReadDir(h.userDir("")) // none yet: nobody was ever added
	for _, d := range dirs {
		m := removedDir.FindStringSubmatch(d.Name())
		if m == nil || !d.IsDir() {
			continue
		}
		at, _ := time.ParseInLocation(copyStamp, m[2], time.Local)
		u := removedUser{ID: d.Name(), Name: m[1], At: at.Unix()}
		_ = filepath.WalkDir(h.userDir(d.Name()), func(_ string, f os.DirEntry, err error) error {
			if err == nil && f.Type().IsRegular() {
				if i, err := f.Info(); err == nil {
					u.Size += i.Size()
				}
			}
			return nil
		})
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b removedUser) int { return cmp.Compare(b.At, a.At) })
	return out
}

// eraseRemoved deletes the kept data of a removed user for good.
func (s *Server) eraseRemoved(w http.ResponseWriter, r *http.Request) {
	s.hub.editMu.Lock()
	defer s.hub.editMu.Unlock()
	id := r.PathValue("id")
	if !slices.ContainsFunc(s.hub.removed(), func(u removedUser) bool { return u.ID == id }) { // only ever a folder from the list
		jsonErr(w, 404, "Not found")
		return
	}
	if err := os.RemoveAll(s.hub.userDir(id)); err != nil {
		s.Log.Error("erase removed user", "err", err)
		jsonErr(w, 500, "Deleting failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

const passwordRule = "Choose a password of at least 8 characters that is not too common"

func (s *Server) addUser(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password string }
	if !decode(w, r, &in) {
		return
	}
	in.Name = cleanName(in.Name)
	if !userName.MatchString(in.Name) {
		jsonErr(w, 400, "A name has 1 to 32 letters, digits, - or _")
		return
	}
	if isWeakPassword(in.Password) {
		jsonErr(w, 400, passwordRule)
		return
	}
	h := s.hub
	h.editMu.Lock()
	defer h.editMu.Unlock()
	h.mu.RLock()
	_, taken := h.users[in.Name]
	h.mu.RUnlock()
	if taken || in.Name == cleanName(s.username()) {
		jsonErr(w, 409, "That name is already taken")
		return
	}
	_, err := h.setAside(in.Name) // left behind when a removal went wrong
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	var hash string
	if err == nil {
		hash, err = hashPassword(in.Password)
	}
	if err == nil {
		_, err = s.St.DB.Exec(`INSERT INTO users(name,hash) VALUES(?,?)`, in.Name, hash)
	}
	if err == nil {
		if err = h.open(in.Name); err != nil {
			_, e := s.St.DB.Exec(`DELETE FROM users WHERE name=?`, in.Name)
			err = errors.Join(err, e)
		}
	}
	if err != nil {
		s.Log.Error("add user", "err", err)
		jsonErr(w, 500, "Adding the user failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// setUserPassword also logs that user out everywhere.
func (s *Server) setUserPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !decode(w, r, &in) {
		return
	}
	if isWeakPassword(in.Password) {
		jsonErr(w, 400, passwordRule)
		return
	}
	h := s.hub
	h.editMu.Lock()
	defer h.editMu.Unlock()
	name := r.PathValue("name")
	h.mu.RLock()
	m := h.users[name]
	h.mu.RUnlock()
	if m == nil {
		jsonErr(w, 404, "Not found")
		return
	}
	hash, err := hashPassword(in.Password)
	if err == nil {
		_, err = s.St.DB.Exec(`UPDATE users SET hash=? WHERE name=?`, hash, name)
	}
	if err == nil {
		_, err = m.srv.St.DB.Exec(`DELETE FROM sessions`)
	}
	if err == nil {
		err = h.dropLink(name)
	}
	if err != nil {
		s.Log.Error("set password", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// changeOwnPassword is for the added users; it logs them out everywhere else. It must not take editMu: removeUser
// holds that while it waits for this request to end. Matching on the old hash keeps it safe without.
func (s *Server) changeOwnPassword(w http.ResponseWriter, r *http.Request) {
	if s.hub == nil || s.isAdmin() {
		jsonErr(w, 400, "The main user's password is PLAYTRAIL_PASSWORD on the server")
		return
	}
	if !s.loginLimit.allow(s.clientIP(r)) {
		jsonErr(w, 429, "Too many attempts, try again in a minute")
		return
	}
	var in struct{ Current, Password string }
	if !decode(w, r, &in) {
		return
	}
	if isWeakPassword(in.Password) {
		jsonErr(w, 400, passwordRule)
		return
	}
	c, err := r.Cookie(cookieName)
	if err != nil {
		jsonErr(w, 401, "Not logged in")
		return
	}
	db, stored := s.hub.main.srv.St.DB, ""
	if err := db.QueryRow(`SELECT hash FROM users WHERE name=?`, s.Cfg.Username).Scan(&stored); err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.Log.Error("change password", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	if !verifyPassword(stored, in.Current) {
		jsonErr(w, 403, "Your current password is wrong") // not 401: the app takes that as logged out
		return
	}
	var n int64
	hash, err := hashPassword(in.Password)
	if err == nil {
		var res sql.Result
		if res, err = db.Exec(`UPDATE users SET hash=? WHERE name=? AND hash=?`, hash, s.Cfg.Username, stored); err == nil {
			n, err = res.RowsAffected()
		}
	}
	if err == nil && n == 0 {
		jsonErr(w, 409, "Your password was just changed by someone else")
		return
	}
	if err == nil {
		_, err = s.St.DB.Exec(`DELETE FROM sessions WHERE id<>?`, hashToken(c.Value))
	}
	if err == nil {
		err = s.hub.dropLink(s.account()) // whoever knew the old password may have made it
	}
	if err != nil {
		s.Log.Error("change password", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// setAside renames a user's folder, so nobody who gets that name later sees what is in it. It returns the new folder.
func (h *Hub) setAside(name string) (string, error) {
	dir := h.userDir("removed." + name + "." + time.Now().Format(copyStamp))
	return dir, os.Rename(h.userDir(name), dir)
}

// removeUser ends the account; the data is set aside, so a new user with the same name starts empty. With ?data=erase
// it is deleted for good.
func (s *Server) removeUser(w http.ResponseWriter, r *http.Request) {
	h := s.hub
	h.editMu.Lock()
	defer h.editMu.Unlock()
	name := r.PathValue("name")
	h.mu.RLock()
	m := h.users[name]
	h.mu.RUnlock()
	if m == nil {
		jsonErr(w, 404, "Not found")
		return
	}
	_, err := s.St.DB.Exec(`DELETE FROM users WHERE name=?`, name)
	if err == nil {
		_, err = ResetTwoFactor(s.St, name) // or the next user with this name would need the codes of this one
	}
	if err == nil {
		err = h.dropLink(name)
	}
	if err != nil {
		jsonErr(w, 500, "Deleting failed")
		return
	}
	h.mu.Lock()
	delete(h.users, name)
	h.mu.Unlock()
	m.close()
	dir, err := h.setAside(name)
	if err != nil {
		s.Log.Error("set user data aside", "err", err)
		jsonErr(w, 500, "The user is gone, but their data folder could not be renamed")
		return
	}
	if r.URL.Query().Get("data") == "erase" {
		if err := os.RemoveAll(dir); err != nil {
			s.Log.Error("erase user data", "err", err)
			jsonErr(w, 500, "The user is gone, but not all of their data could be deleted")
			return
		}
	}
	jsonOK(w, map[string]any{"ok": true})
}
