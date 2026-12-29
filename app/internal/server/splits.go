package server

import (
	"net/http"

	"playtrail/internal/store"
)

// listSplits shows the artists stored as one name that look like several, sure or not. Nothing is split until someone chooses to.
func (s *Server) listSplits(w http.ResponseWriter, r *http.Request) {
	found, err := s.St.StoredCredits()
	if err != nil {
		s.Log.Error("finding joined artists", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, map[string]any{"items": found})
}

// splitChosen splits the artists someone ticked, after a copy of the database went into backups/. Each is a change of
// its own: when the server stops halfway, the rest is simply still in the list.
func (s *Server) splitChosen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []struct {
			ID   int64
			Name string
		}
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Items) == 0 || len(in.Items) > 5000 {
		jsonErr(w, 400, "This is not possible")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	found, err := s.St.StoredCredits() // the list on the screen can be old
	if err != nil {
		s.Log.Error("finding joined artists", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	now := map[int64]store.StoredCredit{}
	for _, c := range found {
		now[c.ID] = c
	}
	var todo []store.StoredCredit
	for _, it := range in.Items {
		if c, ok := now[it.ID]; ok && c.Name == it.Name {
			todo = append(todo, c)
			delete(now, it.ID)
		}
	}
	split, moved, done := 0, map[int64]int64{}, func(bool) {}
	if len(todo) > 0 {
		var images []string
		for _, c := range todo {
			images = append(images, c.Image)
		}
		if done, err = s.splitCopy(images...); err != nil {
			s.Log.Error("safety copy before splitting", "err", err)
			jsonErr(w, 500, "Creating the safety copy failed, nothing was split")
			return
		}
	}
	joined := make([]int64, len(todo))
	for i, c := range todo {
		joined[i] = c.ID
	}
	albums, tracks, dupErr := s.St.Credited(joined)
	var before store.Dupes // two of the joined artists can have the same album: only together they make it double
	if len(todo) > 1 && dupErr == nil {
		before, dupErr = s.St.FindDuplicates()
	}
	for _, c := range todo {
		ids, err := s.St.SplitArtist(c.ID, c.Names)
		if err != nil {
			s.Log.Warn("splitting artist failed", "name", c.Name, "err", err)
			continue
		}
		split++
		moved[c.ID] = ids[0] // so that going back to its page still works
		if c.Image != "" && s.Art != nil {
			s.St.DeleteUnreferencedImage(s.Art.Dir, c.Image)
		}
	}
	done(split > 0)
	if split > 0 {
		s.Changed()
	}
	doubles := false // whether something is in the library twice since the split; only a hint, the split itself is done
	if split > 0 && dupErr == nil {
		var d store.Dupes
		if d, dupErr = s.St.FindDuplicates(); dupErr == nil {
			doubles = d.Meets(albums, tracks) || len(todo) > 1 && d.NewSince(before)
		}
	}
	if dupErr != nil {
		s.Log.Warn("looking for duplicates after splitting failed", "err", dupErr)
	}
	jsonOK(w, map[string]any{"split": split, "skipped": len(in.Items) - split, "moved": moved, "doubles": doubles})
}

// keepWhole remembers that such a name is one artist, or with undo forgets it again.
func (s *Server) keepWhole(w http.ResponseWriter, r *http.Request) {
	var in struct{ Undo bool }
	if !decode(w, r, &in) {
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	if err := s.St.KeepWhole(pathID(r), in.Undo); err != nil {
		s.curateErr(w, "keeping an artist whole", err)
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}
