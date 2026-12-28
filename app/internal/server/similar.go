package server

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"sync"
	"time"

	"playtrail/internal/store"
)

// Similar artists for the bottom of an artist page. Last.fm knows who the same people listen to, Deezer has a list of its
// own; an artist that both name comes first. Off until switched on, as both get the names of your artists that way.

const (
	similarSwitch  = "follow_fm_similar" // "1" is on
	similarBatch   = 90                  // per round of RunFollow (two minutes), one a second
	similarRefresh = 180 * 24 * time.Hour
	similarKeep    = 30 // stored per artist
	similarShow    = 18
	similarNew     = 6   // of those, at most this many that are not in the library
	deezerWeight   = 0.6 // of the first artist on its list; the first one of Last.fm has 1
)

var similarPause = time.Second // between two artists

func (s *Server) similarOn() bool {
	return s.St.Setting(similarSwitch, "") == "1" && s.fmKey() != "" && s.May(fmFollow.path)
}

// findSimilar asks both services about an artist.
func (s *Server) findSimilar(ctx context.Context, artist string) ([]store.Similar, error) {
	like, err := s.fmAbout(ctx, "artist.getSimilar", artist)
	if err != nil {
		return nil, err
	}
	var related []string
	if s.Art != nil {
		if related, err = s.Art.Related(ctx, artist); err != nil {
			s.Log.Warn("similar artists", "source", "deezer", "err", err) // Last.fm alone will do
		}
	}
	return blend(artist, like, related), nil
}

// blend makes one list of both answers, the best first.
func blend(artist string, like []fmEntry, related []string) []store.Similar {
	at, out := map[string]int{}, []store.Similar{}
	add := func(name string, score float64) {
		key := store.Key(name)
		if key == "" || key == store.Key(artist) || score <= 0 {
			return
		}
		if i, ok := at[key]; ok {
			out[i].Score += score
			return
		}
		at[key] = len(out)
		out = append(out, store.Similar{Name: cut(name, 200), Score: score})
	}
	for _, x := range like {
		match, _ := x.Match.Float64()
		add(x.Name, match)
	}
	for i, name := range related {
		add(name, deezerWeight*(1-float64(i)/float64(len(related))))
	}
	slices.SortStableFunc(out, func(a, b store.Similar) int { return cmp.Compare(b.Score, a.Score) })
	return out[:min(len(out), similarKeep)]
}

// lookupSimilar looks up the next artists; Last.fm not answering ends the round.
func (s *Server) lookupSimilar(ctx context.Context) {
	if !s.similarOn() {
		return
	}
	if _, busy := s.following.LoadOrStore(similarSwitch, true); busy {
		return
	}
	defer s.following.Delete(similarSwitch)
	todo, err := s.St.WithoutSimilar(time.Now().Add(-similarRefresh).Unix(), similarBatch)
	if err != nil {
		s.Log.Error("similar artists", "err", err)
		return
	}
	for _, a := range todo {
		if !s.similarOn() {
			return
		}
		if err := s.fillSimilar(ctx, a.ID, a.Title); err != nil {
			s.Log.Warn("similar artists", "err", err)
			return
		}
		if !sleepCtx(ctx, similarPause) {
			return
		}
	}
}

func (s *Server) fillSimilar(ctx context.Context, id int64, name string) error {
	list, err := s.findSimilar(ctx, name)
	if err != nil {
		return err
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	return s.St.SetSimilar(id, name, time.Now().Unix(), list)
}

// similarItem has an id only when the artist is in the library.
type similarItem struct {
	store.Item
	tried bool // a picture was looked for
}

// similarTo makes the list for the page out of what is stored.
func (s *Server) similarTo(id int64, found []store.Similar) []similarItem {
	out, seen, strangers := []similarItem{}, map[int64]bool{id: true}, 0
	for _, x := range found {
		if len(out) == similarShow {
			break
		}
		if it, ok := s.St.ArtistByName(x.Name); ok {
			if !seen[it.ID] {
				seen[it.ID] = true
				out = append(out, similarItem{it, true})
			}
			continue
		}
		if strangers++; strangers > similarNew {
			continue
		}
		image, tried := s.St.StrangerImage(x.Name)
		if image != "" && imageFile(s.Cfg.DataDir, image, 1) == "" { // gone after a restore
			image, tried = "", false
		}
		out = append(out, similarItem{store.Item{Title: x.Name, Image: image}, tried})
	}
	return out
}

// apiSimilar answers with what is known. "pending" says that ?wait=1 can find more: the artists, or pictures of those
// that are not in the library.
func (s *Server) apiSimilar(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	name, found, at, err := s.St.SimilarTo(id)
	if err != nil {
		jsonErr(w, 404, "Not found")
		return
	}
	if s.St.Setting(similarSwitch, "") != "1" {
		jsonOK(w, map[string]any{"items": []store.Item{}})
		return
	}
	wait := r.URL.Query().Get("wait") != "" && s.lineUp(r, &s.similarMu)
	if wait { // the artists first, and their pictures the next time
		defer s.similarMu.Unlock()
		if name, found, at, err = s.St.SimilarTo(id); err == nil && at == 0 && s.similarOn() { // somebody else may have waited for it too
			wait = false
			if err = s.fillSimilar(r.Context(), id, name); err != nil {
				s.Log.Warn("similar artists", "err", err)
			}
			_, found, _, err = s.St.SimilarTo(id)
			at = 1 // not again for this page, also when it failed
		}
	}
	if err != nil {
		jsonErr(w, 500, "Loading failed")
		return
	}
	items := s.similarTo(id, found)
	pictures := s.Art != nil && s.Art.Searching()
	pending := at == 0 && s.similarOn()
	out, bare := make([]store.Item, len(items)), []int64{}
	for i, it := range items {
		if it.ID > 0 && it.Image == "" {
			bare = append(bare, it.ID)
		}
		if !it.tried && pictures {
			if wait {
				it.Image = s.strangerPicture(r.Context(), it.Title)
			} else {
				pending = true
			}
		}
		out[i] = it.Item
	}
	if len(bare) > 0 && pictures {
		s.Art.Want("artist", bare...)
	}
	jsonOK(w, map[string]any{"items": out, "pending": pending && !wait})
}

// strangerPicture looks for the picture of an artist that is not in the library.
func (s *Server) strangerPicture(ctx context.Context, name string) string {
	image, err := s.Art.Lookup(ctx, "artist", name, "")
	if err != nil { // a source did not answer: next time again
		return ""
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	if err := s.St.SetStrangerImage(name, image); err != nil {
		s.Log.Error("similar artists", "err", err)
	}
	return image
}

// lineUp waits for a turn. A visitor does not get in line: with a few slow lookups they would hold up the owner.
func (s *Server) lineUp(r *http.Request, mu *sync.Mutex) bool {
	if s.authed(r) {
		mu.Lock()
		return true
	}
	return mu.TryLock()
}

func (s *Server) setSimilar(w http.ResponseWriter, r *http.Request) {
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
	if err := s.St.SetSetting(similarSwitch, v); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	if in.On {
		s.jobs.Go(func() { s.lookupSimilar(s.Ctx()) })
	}
	jsonOK(w, map[string]any{"ok": true})
}
