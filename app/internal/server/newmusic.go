package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// New music for the page For you: artists that Last.fm finds similar to the ones you play now, and albums of those you
// play now that you never heard. Off until switched on, as Last.fm gets the names of the artists you play most that way.

const (
	newSwitch = "follow_fm_new" // "1" is on
	newSaved  = "new_picks"
	newEvery  = 7 * 24 * time.Hour
	newDays   = 90 // an artist of now was played in this time
	newSeeds  = 30
	newPool   = 60 // artists to choose from; the page shows a part of them
	newPerWhy = 4  // artists that are there for the same one
	newShow   = 8  // new pictures that show up together
)

var newPause = time.Second // between two requests

// newPick is an artist, or with Album an album, that is not in the library.
type newPick struct {
	Artist string  `json:"artist"`
	Album  string  `json:"album,omitempty"`
	Why    string  `json:"why,omitempty"`
	Image  string  `json:"image,omitempty"`
	Tried  bool    `json:"tried,omitempty"` // no source has a picture
	Score  float64 `json:"score,omitempty"`
}

func (p newPick) key() string { return store.Key(p.Artist) + "\x00" + store.Key(p.Album) }

func (p newPick) kind() string {
	if p.Album == "" {
		return "artist"
	}
	return "album"
}

type newPicks struct {
	At    int64     `json:"at"`
	Items []newPick `json:"items"`
}

func (s *Server) newOn() bool {
	return s.St.Setting(newSwitch, "") == "1" && s.fmKey() != "" && s.May(fmFollow.path)
}

func (s *Server) readNew(key string) (got newPicks) {
	_ = json.Unmarshal([]byte(s.St.Setting(key, "{}")), &got)
	return
}

// loadNew reads a saved list without what came into the library since, and without pictures that are gone after a restore.
func (s *Server) loadNew(key string) newPicks {
	got := s.readNew(key)
	got.Items = slices.DeleteFunc(got.Items, func(p newPick) bool { return !s.St.Unknown(p.Artist, p.Album) })
	for i, p := range got.Items {
		if p.Image != "" && imageFile(s.Cfg.DataDir, p.Image, 1) == "" {
			got.Items[i].Image, got.Items[i].Tried = "", false
		}
	}
	return got
}

// saveNew keeps a list, with the pictures it had, and removes the pictures that are no longer in it.
func (s *Server) saveNew(key string, list newPicks) error {
	s.newMu.Lock()
	defer s.newMu.Unlock()
	had, left := map[string]newPick{}, []string{}
	for _, p := range s.readNew(key).Items {
		had[p.key()] = p
	}
	for i, p := range list.Items {
		if old, ok := had[p.key()]; ok && p.Image == "" {
			list.Items[i].Image, list.Items[i].Tried = old.Image, old.Tried
		}
		delete(had, p.key())
	}
	for _, p := range had {
		left = append(left, p.Image)
	}
	b, err := json.Marshal(list)
	if err == nil {
		err = s.St.SetSetting(key, string(b))
	}
	if err == nil && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, left...)
	}
	return err
}

// lookupNew makes a new list once a week, and looks for the pictures that are missing in it and in the answer of the AI service.
func (s *Server) lookupNew(ctx context.Context) {
	if _, busy := s.following.LoadOrStore(newSaved, true); busy {
		return
	}
	defer s.following.Delete(newSaved)
	if s.newOn() && time.Since(time.Unix(s.loadNew(newSaved).At, 0)) > newEvery {
		items, err := s.findNew(ctx)
		if err == nil {
			s.RestoreMu.RLock()
			err = s.saveNew(newSaved, newPicks{time.Now().Unix(), items})
			s.RestoreMu.RUnlock()
		}
		if err != nil {
			s.Log.Warn("new music", "err", err)
			return
		}
		s.Changed()
	}
	s.picturesForNew(ctx, aiSaved)
	s.picturesForNew(ctx, newSaved)
}

// picturesForNew looks for the pictures of a saved list, which no item in the library asks for.
func (s *Server) picturesForNew(ctx context.Context, key string) {
	if s.Art == nil || !s.Art.Searching() {
		return
	}
	found := map[string]newPick{}
	save := func() {
		s.newMu.Lock()
		list := s.readNew(key) // it can be another one by now
		for i, p := range list.Items {
			if f, ok := found[p.key()]; ok {
				list.Items[i].Image, list.Items[i].Tried = f.Image, f.Tried
			}
		}
		b, _ := json.Marshal(list)
		err := s.St.SetSetting(key, string(b))
		s.newMu.Unlock()
		if err != nil {
			s.Log.Error("new music", "err", err)
		}
		clear(found)
		s.Changed()
	}
	for _, p := range s.loadNew(key).Items {
		if p.Image != "" || p.Tried {
			continue
		}
		image, err := s.Art.Lookup(ctx, p.kind(), p.Artist, p.Album)
		if ctx.Err() != nil {
			break
		}
		if err != nil { // a source did not answer: next round again
			continue
		}
		p.Image, p.Tried = image, image == ""
		if found[p.key()] = p; len(found) == newShow {
			save()
		}
	}
	if len(found) > 0 {
		save()
	}
}

// findNew asks Last.fm two things about each artist you play a lot now: who is similar, and what their best known albums are.
func (s *Server) findNew(ctx context.Context) ([]newPick, error) {
	seeds, err := s.St.Top("artist", time.Now().AddDate(0, 0, -newDays).Unix(), newSeeds, 0)
	if err != nil {
		return nil, err
	}
	type similar struct {
		newPick
		best float64
	}
	artists, albums := map[string]*similar{}, []newPick{}
	for _, seed := range seeds {
		weight := math.Log1p(float64(seed.Count))
		like, err := s.fmAbout(ctx, "artist.getSimilar", seed.Title)
		if err != nil {
			return nil, err
		}
		for _, x := range like {
			match, _ := x.Match.Float64()
			if x.Name == "" || match <= 0 || !s.St.Unknown(x.Name, "") {
				continue
			}
			a := artists[store.Key(x.Name)]
			if a == nil {
				a = &similar{newPick: newPick{Artist: cut(x.Name, 200)}}
				artists[store.Key(x.Name)] = a
			}
			a.Score += match * weight
			if match*weight > a.best {
				a.best, a.Why = match*weight, seed.Title
			}
		}
		if !sleepCtx(ctx, newPause) {
			return nil, ctx.Err()
		}
		top, err := s.fmAbout(ctx, "artist.getTopAlbums", seed.Title)
		if err != nil {
			return nil, err
		}
		for _, x := range top {
			plays, _ := x.Plays.Float64()
			if most, _ := top[0].Plays.Float64(); plays*20 < most { // hardly known: often a wrong name of another album
				break
			}
			if x.Name != "" && x.Name != "(null)" && s.St.Unheard(seed.ID, x.Name) {
				albums = append(albums, newPick{Artist: seed.Title, Album: cut(x.Name, 200), Score: weight})
				break
			}
		}
		if !sleepCtx(ctx, newPause) {
			return nil, ctx.Err()
		}
	}
	all := make([]newPick, 0, len(artists))
	for _, a := range artists {
		all = append(all, a.newPick)
	}
	slices.SortFunc(all, func(a, b newPick) int { return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Artist, b.Artist)) })
	why := map[string]int{}
	all = slices.DeleteFunc(all, func(p newPick) bool { why[p.Why]++; return why[p.Why] > newPerWhy })
	return append(all[:min(len(all), newPool)], albums...), nil
}

// fmEntry is an artist or album in an answer of Last.fm.
type fmEntry struct {
	Name  string      `json:"name"`
	Match json.Number `json:"match"` // similar artists: 0 to 1
	Plays json.Number `json:"playcount"`
}

// fmAbout asks Last.fm for a list that belongs to an artist; none when it does not know the artist.
func (s *Server) fmAbout(ctx context.Context, method, artist string) ([]fmEntry, error) {
	q := url.Values{"method": {method}, "artist": {artist}, "autocorrect": {"1"}, "limit": {"30"}, "api_key": {s.fmKey()}, "format": {"json"}}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return nil, errors.New("Could not reach Last.fm.") // never the error itself: its URL holds the key
	}
	defer res.Body.Close()
	var body struct {
		Error   int `json:"error"`
		Similar struct {
			List json.RawMessage `json:"artist"`
		} `json:"similarartists"`
		Top struct {
			List json.RawMessage `json:"album"`
		} `json:"topalbums"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&body) != nil {
		return nil, errFMBusy
	}
	switch body.Error {
	case 0:
	case 6: // unknown artist
		return nil, nil
	case 29, 8, 11, 16:
		return nil, errFMBusy
	default:
		s.Log.Warn("new music", "error", body.Error)
		return nil, errFMKey
	}
	raw := strings.TrimSpace(string(body.Similar.List) + string(body.Top.List))
	if strings.HasPrefix(raw, "{") { // one item comes as an object instead of a list
		raw = "[" + raw + "]"
	}
	var list []fmEntry
	if raw != "" && json.Unmarshal([]byte(raw), &list) != nil {
		return nil, errFMBusy
	}
	return list, nil
}

// newShelves draws from the saved list for the page.
func (s *Server) newShelves(pick func([]store.Pick) []store.Pick) (artists, albums shelf) {
	artists, albums = shelf{ID: "newartists", Kind: "artist"}, shelf{ID: "newalbums", Kind: "album"}
	if !s.newOn() {
		return
	}
	list := s.loadNew(newSaved).Items
	for _, sh := range []*shelf{&artists, &albums} {
		var from []store.Pick
		for i, p := range list {
			if p.kind() == sh.Kind {
				from = append(from, store.Pick{ID: int64(i), Score: p.Score})
			}
		}
		for _, x := range pick(from) {
			p := list[x.ID]
			it := store.Item{Title: p.Album, Sub: p.Artist, Image: p.Image}
			if sh.Kind == "artist" {
				it = store.Item{Title: p.Artist, Image: p.Image}
			}
			sh.Items = append(sh.Items, suggestion{Item: it, Why: p.Why})
		}
	}
	return
}

func (s *Server) setNew(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	v := "0"
	if in.On {
		if s.fmKey() == "" {
			jsonErr(w, 409, "Enter a Last.fm API key.")
			return
		}
		if !s.May(fmFollow.path) {
			jsonErr(w, 409, offMsg)
			return
		}
		v = "1"
	}
	if err := s.St.SetSetting(newSwitch, v); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	if in.On {
		s.jobs.Go(func() { s.lookupNew(s.Ctx()) })
	}
	jsonOK(w, map[string]any{"ok": true})
}
