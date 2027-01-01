package server

import (
	"cmp"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// Loved songs, in step with Last.fm. Reading them there needs only the user name and the API key that following already
// has. Loving songs there needs the shared secret of that key and the user's permission, given once on last.fm.

const (
	lovedSwitch = "follow_fm_loved" // "0" is off
	lovedSeen   = "follow_fm_loved_seen"
	lovedStatus = "follow_fm_loved_status"
	fmSecret    = "follow_fm_secret"
	fmSession   = "follow_fm_session"
	lovedPage   = 1000 // the most Last.fm returns at once
	lovedFirst  = 200  // read first: enough for nearly every change
	lovedBatch  = 100  // changes sent per run; the rest goes along with the next one
	lovedEvery  = 10   // seconds between two looks at Last.fm while a page is open
	lovedRetry  = 60   // after an error
)

var (
	fmAuthPage  = "https://www.last.fm/api/auth/"
	fmTokenRe   = regexp.MustCompile(`^[0-9A-Za-z_-]{20,64}$`)
	errFMDenied = errors.New("Last.fm no longer lets Playtrail love songs. Allow it again.")
	errFMSong   = errors.New("Last.fm does not know this song.")
	errFMSecret = errors.New("This shared secret belongs to another API key.")
	errFMToken  = errors.New("Last.fm did not confirm the permission. Try again.")
	errFMAnswer = errors.New("Last.fm sent something Playtrail could not read.")
)

func (s *Server) routesLoved(mux *http.ServeMux) {
	w := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, s.requireLogin(h, true)) }
	mux.HandleFunc("GET /api/v1/loved", s.readable(s.apiLoved))
	mux.HandleFunc("POST /api/v1/loved/of", s.requireLogin(s.lovedOf, false))
	w("POST /api/v1/tracks/{id}/love", s.setLoved)
	w("POST /api/v1/follow/lastfm/loved", s.setLovedSync)
	w("POST /api/v1/follow/lastfm/allow", s.askToLove)
	w("POST /api/v1/follow/lastfm/allowed", s.allowedToLove)
	w("DELETE /api/v1/follow/lastfm/allow", s.stopLoving)
}

func (s *Server) apiLoved(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	items, err := s.St.LovedList(q, qInt(r, "limit", 60), qInt(r, "offset", 0))
	if err != nil {
		s.Log.Error("loved", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	total, _ := s.St.LovedCount()
	jsonOK(w, map[string]any{"total": total, "items": items})
}

// lovedOf tells which of the songs on a page are loved.
func (s *Server) lovedOf(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !decode(w, r, &in) {
		return
	}
	ids, err := s.St.LovedOf(in.IDs)
	if err != nil {
		s.Log.Error("loved", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, map[string]any{"loved": ids})
}

// heartsChanged moves on what /now calls "hearts", so an open page knows when to look at them again.
func (s *Server) heartsChanged() int64 {
	now := time.Now().UnixMilli()
	s.hearts.Store(now)
	s.Changed()
	return now
}

// watchLoved keeps the hearts close to Last.fm while somebody has a page open: every /now request calls it.
func (s *Server) watchLoved() {
	now, next := time.Now().Unix(), s.lovedNext.Load()
	if now >= next && s.lovedNext.CompareAndSwap(next, now+lovedEvery) {
		s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	}
}

func (s *Server) setLoved(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Love bool `json:"love"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.RestoreMu.RLock()
	err := s.St.SetLoved(pathID(r), in.Love)
	s.RestoreMu.RUnlock()
	if errors.Is(err, sql.ErrNoRows) {
		jsonErr(w, 404, "Not found")
		return
	}
	if err != nil {
		s.Log.Error("love", "err", err)
		jsonErr(w, 500, "Saving failed")
		return
	}
	hearts := s.heartsChanged()
	s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	jsonOK(w, map[string]any{"ok": true, "hearts": hearts})
}

// ---------- in step with Last.fm ----------

// syncLoved brings the loved songs here and on Last.fm in line: first what changed there, then what changed here.
func (s *Server) syncLoved(ctx context.Context) {
	user, key := s.St.Setting(fmFollow.k("user"), ""), s.fmKey()
	still := func() bool {
		return ctx.Err() == nil && s.St.Setting(fmFollow.k("user"), "") == user && s.May(fmFollow.path) && s.St.Setting(lovedSwitch, "") != "0"
	}
	if user == "" || key == "" || !still() {
		return
	}
	if _, busy := s.following.LoadOrStore(lovedSwitch, true); busy {
		return
	}
	defer s.following.Delete(lovedSwitch)
	var err error
	for sent := 1; err == nil && sent > 0 && sent < lovedBatch; { // once more after sending: only a song seen there can be unloved there
		if err = s.pullLoved(ctx, user, key, still); err == nil {
			sent, err = s.sendLoved(ctx, key, still)
		}
	}
	if err != nil {
		s.lovedNext.Store(time.Now().Unix() + lovedRetry)
	}
	if !still() {
		return
	}
	msg := ""
	if err != nil && !passes(err) {
		msg = err.Error()
	}
	if msg != s.St.Setting(lovedStatus, "") {
		_ = s.St.SetSetting(lovedStatus, msg)
	}
}

// pullLoved reads the list only when its length or its newest song is not what it was, and only as far as it takes to
// explain the difference.
func (s *Server) pullLoved(ctx context.Context, user, key string, still func() bool) error {
	newest, total, err := s.fetchLoved(ctx, user, key, 1, 1)
	if err != nil {
		return err
	}
	seen := strconv.Itoa(total)
	if len(newest) > 0 {
		seen += ":" + strconv.FormatInt(newest[0].At, 10)
	}
	before := s.St.Setting(lovedSeen, "")
	if seen == before {
		return nil
	}
	known, _, _ := strings.Cut(before, ":")
	had, err := strconv.Atoi(known)
	size := lovedFirst
	if err != nil { // never read before
		size = lovedPage
	}
	var songs []store.Loved
	for page := 1; ; page++ {
		var part []store.Loved
		if total > 0 {
			if part, _, err = s.fetchLoved(ctx, user, key, page, size); err != nil {
				return err
			}
		}
		songs = append(songs, part...)
		if done, err := s.mergeLoved(songs, total, total-had, len(part) == 0, still); done || err != nil {
			if err != nil {
				return err
			}
			break
		}
		if size == lovedFirst {
			songs, page, size = nil, 0, lovedPage
		}
		if !sleepCtx(ctx, 250*time.Millisecond) {
			return nil
		}
	}
	if !still() {
		return nil
	}
	return s.St.SetSetting(lovedSeen, seen)
}

// mergeLoved takes over what was read so far, if that is enough; end is when Last.fm has no more.
func (s *Server) mergeLoved(songs []store.Loved, total, grew int, end bool, still func() bool) (done bool, err error) {
	if !still() {
		return true, nil
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	var changed bool
	if whole := len(songs) >= total; whole || end {
		done = true
		changed, err = s.St.MergeLoved(songs, whole)
	} else {
		changed, done, err = s.St.MergeNewestLoved(songs, grew)
	}
	if err != nil {
		s.Log.Error("loved songs", "err", err)
		return false, errors.New("Saving failed")
	}
	if changed {
		s.heartsChanged()
	}
	return done, nil
}

// sendLoved tells Last.fm what was loved and unloved here, when it may, and how many songs that were.
func (s *Server) sendLoved(ctx context.Context, key string, still func() bool) (int, error) {
	secret, session := s.fmSharedSecret(), s.St.Setting(fmSession, "")
	if secret == "" || session == "" {
		return 0, nil
	}
	changes, err := s.St.LovedUnsent(lovedBatch)
	if err != nil {
		return 0, err
	}
	for i, c := range changes {
		if !still() || i > 0 && !sleepCtx(ctx, 250*time.Millisecond) {
			return i, nil
		}
		method := map[bool]string{true: "track.love", false: "track.unlove"}[c.Love]
		err := s.fmSigned(ctx, secret, url.Values{"method": {method}, "artist": {c.Artist}, "track": {c.Title}, "api_key": {key}, "sk": {session}}, nil)
		if errors.Is(err, errFMDenied) {
			_ = s.St.DeleteSetting(fmSession)
		}
		if err != nil && !errors.Is(err, errFMSong) { // a song it does not know stays loved here only
			return i, err
		}
		if err := s.St.LovedSent(c); err != nil {
			return i, err
		}
	}
	return len(changes), nil
}

// fetchLoved fetches one page of loved songs, newest first, and how many there are in all.
func (s *Server) fetchLoved(ctx context.Context, user, key string, page, limit int) ([]store.Loved, int, error) {
	q := url.Values{"method": {"user.getlovedtracks"}, "user": {user}, "api_key": {key}, "format": {"json"},
		"limit": {strconv.Itoa(limit)}, "page": {strconv.Itoa(page)}}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return nil, 0, errors.New("Could not reach Last.fm.") // never the error itself: its URL holds the key
	}
	var body struct {
		Loved struct {
			Track oneOrMore[struct {
				Name   string `json:"name"`
				Artist struct {
					Name string `json:"name"`
				} `json:"artist"`
				Date struct {
					UTS string `json:"uts"`
				} `json:"date"`
			}] `json:"track"`
			Attr struct {
				Total string `json:"total"`
			} `json:"@attr"`
		} `json:"lovedtracks"`
	}
	if err := fmAnswer(res, &body); err != nil {
		return nil, 0, err
	}
	total, err := strconv.Atoi(body.Loved.Attr.Total)
	if err != nil { // without it a short list could pass for the whole one
		return nil, 0, errFMAnswer
	}
	out := make([]store.Loved, 0, len(body.Loved.Track))
	for _, t := range body.Loved.Track {
		at, _ := strconv.ParseInt(t.Date.UTS, 10, 64)
		out = append(out, store.Loved{Artists: textnorm.SplitArtists(t.Artist.Name), Title: t.Name, At: at})
	}
	return out, total, nil
}

// oneOrMore reads a list that Last.fm sends as a single object when it holds one thing.
type oneOrMore[T any] []T

func (l *oneOrMore[T]) UnmarshalJSON(b []byte) error {
	if strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		var one T
		if err := json.Unmarshal(b, &one); err != nil {
			return err
		}
		*l = oneOrMore[T]{one}
		return nil
	}
	return json.Unmarshal(b, (*[]T)(l))
}

// fmAnswer reads an answer of Last.fm into out, or says what it refused.
func fmAnswer(res *http.Response, out any) error {
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return errors.New("Could not reach Last.fm.")
	}
	var refused struct {
		Error int `json:"error"`
	}
	if err := json.Unmarshal(raw, &refused); err != nil {
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			return errFMBusy
		}
		return errFMAnswer
	}
	switch refused.Error {
	case 0:
	case 8, 11, 16, 29:
		return errFMBusy
	case 4, 14, 15:
		return errFMToken
	case 6, 7:
		return errFMSong
	case 9:
		return errFMDenied
	case 13:
		return errFMSecret
	default:
		return errFMKey
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errFMAnswer
	}
	return nil
}

// fmSigned makes a request that Last.fm wants signed. Everything goes in the body, so no key ends up in a URL.
func (s *Server) fmSigned(ctx context.Context, secret string, q url.Values, out any) error {
	q.Set("api_sig", fmSignature(q, secret))
	q.Set("format", "json") // not part of the signature
	req, err := http.NewRequestWithContext(egress.To(ctx, "lastfm"), http.MethodPost, fmAPI, strings.NewReader(q.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	res, err := s.HTTP.Do(req)
	if err != nil {
		return errors.New("Could not reach Last.fm.")
	}
	return fmAnswer(res, out)
}

// fmSignature is how Last.fm wants it: the parameters by name, each name and value in a row, the secret, and md5 over that.
func fmSignature(q url.Values, secret string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(q)) {
		b.WriteString(k + q.Get(k))
	}
	sum := md5.Sum([]byte(b.String() + secret))
	return hex.EncodeToString(sum[:])
}

func (s *Server) fmSharedSecret() string {
	if v := s.St.Setting(fmSecret, ""); v != "" {
		return v
	}
	if s.St.Setting(fmFollow.k("key"), "") != "" { // a secret belongs to one key
		return ""
	}
	return s.Cfg.LastfmSecret
}

// ---------- settings ----------

// lovedState is the part about loved songs in the answer of getFollow; never the secret itself.
func (s *Server) lovedState() map[string]any {
	n, _ := s.St.LovedCount()
	return map[string]any{"on": s.St.Setting(lovedSwitch, "") != "0", "count": n, "sends": s.St.Setting(fmSession, "") != "",
		"hasSecret": s.fmSharedSecret() != "", "keyEnd": keyEnd(s.fmKey()), "error": s.St.Setting(lovedStatus, "")}
}

// keyEnd is enough to recognise a key by, for who has several.
func keyEnd(key string) string { return key[max(0, len(key)-4):] }

func (s *Server) setLovedSync(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.St.SetSetting(lovedSwitch, map[bool]string{true: "1", false: "0"}[in.On]); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	if in.On {
		s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	}
	jsonOK(w, map[string]any{"ok": true})
}

// askToLove saves the shared secret and says where on last.fm the user gives permission.
func (s *Server) askToLove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
	}
	if !decode(w, r, &in) {
		return
	}
	key := s.fmKey()
	if key == "" || s.St.Setting(fmFollow.k("user"), "") == "" {
		jsonErr(w, 409, "Not connected")
		return
	}
	if s.St.Setting(fmFollow.k("key"), "") == "" && s.hub != nil && !s.isAdmin() { // the key of the server shows in the address of the page
		jsonErr(w, 409, "Enter a Last.fm API key.")
		return
	}
	if in.Secret = strings.TrimSpace(in.Secret); in.Secret != "" {
		if !fmKeyRe.MatchString(in.Secret) {
			jsonErr(w, 400, "A shared secret is 32 letters and digits.")
			return
		}
	}
	secret := cmp.Or(in.Secret, s.fmSharedSecret())
	if secret == "" {
		jsonErr(w, 400, "Enter the shared secret of your API key.")
		return
	}
	if err := s.checkSecret(r.Context(), key, secret); err != nil {
		if in.Secret == "" && errors.Is(err, errFMSecret) { // the saved one
			_ = s.St.DeleteSetting(fmSecret)
			_ = s.St.SetSetting(lovedStatus, err.Error()) // stays on the page, a toast is gone in a moment
		}
		jsonErr(w, 400, err.Error())
		return
	}
	if in.Secret != "" {
		if err := s.St.SetSetting(fmSecret, in.Secret); err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
	}
	jsonOK(w, map[string]any{"url": fmAuthPage + "?" + url.Values{"api_key": {key}}.Encode()})
}

// checkSecret asks about a token nobody allowed: Last.fm looks at the signature first, so a wrong secret shows before the user goes there.
func (s *Server) checkSecret(ctx context.Context, key, secret string) error {
	var out struct {
		Token string `json:"token"`
	}
	if err := s.fmSigned(ctx, secret, url.Values{"method": {"auth.getToken"}, "api_key": {key}}, &out); err != nil {
		return err
	}
	err := s.fmSigned(ctx, secret, url.Values{"method": {"auth.getSession"}, "api_key": {key}, "token": {out.Token}}, nil)
	if errors.Is(err, errFMToken) {
		return nil
	}
	return err
}

// allowedToLove trades the token that last.fm sends the user back with for a session that lasts.
func (s *Server) allowedToLove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	user, secret := s.St.Setting(fmFollow.k("user"), ""), s.fmSharedSecret()
	if user == "" || secret == "" {
		jsonErr(w, 409, "Not connected")
		return
	}
	if !fmTokenRe.MatchString(in.Token) {
		jsonErr(w, 400, errFMToken.Error())
		return
	}
	var out struct {
		Session struct {
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"session"`
	}
	if err := s.fmSigned(r.Context(), secret, url.Values{"method": {"auth.getSession"}, "api_key": {s.fmKey()}, "token": {in.Token}}, &out); err != nil {
		_ = s.St.SetSetting(lovedStatus, err.Error()) // stays on the page, a toast is gone in a moment
		jsonErr(w, 400, err.Error())
		return
	}
	if out.Session.Key == "" || !strings.EqualFold(out.Session.Name, user) { // also stops a link that would tie someone else's account to this one
		jsonErr(w, 400, "That is another Last.fm account than the one connected here.")
		return
	}
	if err := s.St.SetSetting(fmSession, out.Session.Key); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) stopLoving(w http.ResponseWriter, _ *http.Request) {
	for _, k := range []string{fmSession, fmSecret} {
		if err := s.St.DeleteSetting(k); err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
	}
	jsonOK(w, map[string]any{"ok": true})
}

// forgetLovedSync is for another Last.fm account, or none: the hearts stay, the rest starts over.
func (s *Server) forgetLovedSync() error {
	for _, k := range []string{fmSession, fmSecret, lovedSeen, lovedStatus} {
		if err := s.St.DeleteSetting(k); err != nil {
			return err
		}
	}
	return s.St.ForgetLovedSync()
}
