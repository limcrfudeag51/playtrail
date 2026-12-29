package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"playtrail/internal/store"
)

// Loved songs belong to Playtrail. Who wants to keeps them in step with other services, and chooses for each one
// whether hearts are fetched from there, sent there, or both. A service is one heartService; the rest is the same for all.

type heartService struct {
	id    string // its switch in Settings → Privacy, and its name in loved_on
	pre   string // its settings: pre is "1" when hearts are fetched, pre+"_send" when they are sent, pre+"_status" the last error
	every int64  // seconds between two looks at it while a page is open
	batch int    // hearts sent per run; the rest goes along with the next one
	gap   time.Duration
	// account says which one is connected, "" for none or when it is paused
	account func(s *Server) string
	// pull takes over what was loved and unloved there
	pull func(s *Server, ctx context.Context, still func() bool) error
	// send loves or unloves one song there; errNoSong when the service does not have it
	send func(s *Server, ctx context.Context, c store.LovedChange) error
}

const (
	heartsRetry = 60  // seconds to wait after an error
	heartsGone  = 200 // more songs than this gone at once is a library that started over, not someone unloving them
	heartsEmpty = 10  // the same, when nothing is left
)

var errNoSong = errors.New("This service does not have this song.")

// a function and not a variable: the services call back into the sync
func heartServices() []heartService {
	return []heartService{lastfmHearts(), navidromeHearts(), jellyfinHearts()}
}

func (v heartService) fetches(s *Server) bool {
	on := s.St.Setting(v.pre, "")
	return on == "1" || on == "" && v.id == fmFollow.path // Last.fm did this before there was a choice
}

func (v heartService) sends(s *Server) bool {
	if v.id == fmFollow.path {
		return s.fmSharedSecret() != "" && s.St.Setting(fmSession, "") != ""
	}
	return s.St.Setting(v.pre+"_send", "") == "1"
}

// syncLoved brings the loved songs here and on the chosen services in line.
func (s *Server) syncLoved(ctx context.Context) { s.syncHearts(ctx, heartServices()) }

// syncHearts does it for these services; false when another run is busy.
func (s *Server) syncHearts(ctx context.Context, due []heartService) bool {
	if _, busy := s.following.LoadOrStore("hearts", true); busy {
		return false
	}
	defer s.following.Delete("hearts")
	before := s.hearts.Load()
	for _, v := range due {
		s.syncHeartsWith(ctx, v)
	}
	if s.hearts.Load() != before { // what changed on one goes to the others right away
		for _, v := range heartServices() {
			s.syncHeartsWith(ctx, v)
		}
	}
	return true
}

// syncHeartsWith first takes over what changed on the service, then tells it what changed here.
func (s *Server) syncHeartsWith(ctx context.Context, v heartService) {
	account := v.account(s)
	still := func() bool { return ctx.Err() == nil && v.account(s) == account }
	fetching := func() bool { return still() && v.fetches(s) }
	if account == "" || !v.fetches(s) && !v.sends(s) {
		return
	}
	err := s.sameAccount(v, account)
	for sent := 1; err == nil && sent > 0 && sent < v.batch; { // once more after sending: only a song seen there can be unloved there
		if fetching() {
			err = v.pull(s, ctx, fetching)
		}
		if err == nil {
			sent, err = s.sendHearts(ctx, v, still)
		}
	}
	if err != nil {
		s.heartsNext.Store(v.id, time.Now().Unix()+heartsRetry)
	}
	if !still() {
		return
	}
	msg := ""
	if err != nil && !passes(err) {
		msg = err.Error()
	}
	if msg != s.St.Setting(v.pre+"_status", "") {
		_ = s.St.SetSetting(v.pre+"_status", msg)
	}
}

// sameAccount starts over with a music server when it is another one than before, or another user there.
func (s *Server) sameAccount(v heartService, account string) error {
	was := s.St.Setting(v.pre+"_of", "")
	if v.id == fmFollow.path || was == account { // Last.fm: forgetLovedSync
		return nil
	}
	if was != "" {
		s.heartsList.Delete(v.id)
		if err := s.St.ForgetLovedSync(v.id); err != nil {
			return err
		}
	}
	return s.St.SetSetting(v.pre+"_of", account)
}

// sendHearts tells the service what was loved and unloved here, when it may, and how many songs that were.
func (s *Server) sendHearts(ctx context.Context, v heartService, still func() bool) (int, error) {
	if !v.sends(s) {
		return 0, nil
	}
	changes, err := s.St.LovedUnsent(v.id, v.batch)
	if err != nil {
		return 0, err
	}
	for i, c := range changes {
		if !still() || !v.sends(s) || i > 0 && !sleepCtx(ctx, v.gap) {
			return i, nil
		}
		if err := v.send(s, ctx, c); err != nil && !errors.Is(err, errNoSong) { // a song it does not know stays loved here only
			return i, err
		}
		if err := s.St.LovedSent(v.id, c); err != nil {
			return i, err
		}
	}
	return len(changes), nil
}

// watchLoved keeps the hearts close to the services while somebody has a page open: every /now request calls it.
func (s *Server) watchLoved() {
	now := time.Now().Unix()
	var due []heartService
	for _, v := range heartServices() {
		next, _ := s.heartsNext.LoadOrStore(v.id, int64(0))
		if now >= next.(int64) && s.heartsNext.CompareAndSwap(v.id, next, now+v.every) {
			due = append(due, v)
		}
	}
	if len(due) > 0 {
		s.jobs.Go(func() { s.syncHearts(s.Ctx(), due) })
	}
}

// ---------- the user's own music servers ----------

// takeLibrary takes over the whole list of a music server. has tells whether that server still has a song: one that is
// gone from its library keeps its heart here.
func (s *Server) takeLibrary(ctx context.Context, service string, songs []store.Loved, has func(context.Context, store.LovedChange) (bool, error), still func() bool) error {
	raw, err := json.Marshal(songs)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if was, ok := s.heartsList.Load(service); ok && was == sum || !still() {
		return nil
	}
	missing, err := s.St.LovedMissing(service, songs)
	if err != nil {
		return err
	}
	if len(missing) <= heartsEmpty || len(songs) > 0 && len(missing) <= heartsGone {
		gone := missing[:0]
		for _, c := range missing {
			there, err := has(ctx, c)
			if err != nil {
				return err
			}
			if !there {
				gone = append(gone, c)
			}
		}
		missing = gone
	}
	if !still() {
		return nil
	}
	if err := s.St.ForgetLovedOn(service, missing); err != nil {
		return err
	}
	if _, err := s.mergeLoved(service, songs, len(songs), 0, true, still); err != nil {
		return err
	}
	if still() {
		s.heartsList.Store(service, sum)
	}
	return nil
}

// ---------- settings ----------

// heartsOf is the part about loved songs in what Settings hears about a service.
func (s *Server) heartsOf(v heartService) map[string]any {
	return map[string]any{"service": v.id, "fetch": v.fetches(s), "send": v.sends(s), "error": s.St.Setting(v.pre+"_status", "")}
}

// chooseHearts switches fetching from a service or sending to it on or off.
func (s *Server) chooseHearts(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Service string `json:"service"`
		Fetch   *bool  `json:"fetch"`
		Send    *bool  `json:"send"`
	}
	if !decode(w, r, &in) {
		return
	}
	all := heartServices()
	i := slices.IndexFunc(all, func(v heartService) bool { return v.id == in.Service })
	if i < 0 || in.Send != nil && in.Service == fmFollow.path { // Last.fm asks for permission first: askToLove
		jsonErr(w, 400, "Unknown service")
		return
	}
	for k, on := range map[string]*bool{all[i].pre: in.Fetch, all[i].pre + "_send": in.Send} {
		if on == nil {
			continue
		}
		if err := s.St.SetSetting(k, strconv.Itoa(map[bool]int{true: 1}[*on])); err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
	}
	_ = s.St.DeleteSetting(all[i].pre + "_status")
	s.jobs.Go(func() { s.syncLoved(s.Ctx()) })
	jsonOK(w, map[string]any{"ok": true})
}
