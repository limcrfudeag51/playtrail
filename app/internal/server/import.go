package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"playtrail/internal/importers"
	"playtrail/internal/store"
)

// imported is what the files of one import add up to.
type imported struct {
	importers.Summary
	files int
	kept  int // hidden by a merge: they come back when that is undone
}

// left counts the lines that are no listen, by reason.
func (t imported) left() map[string]int {
	out := map[string]int{importers.TooShort: 0, importers.NoMusic: 0, importers.Incomplete: t.Invalid}
	for why, n := range t.Left {
		out[why] += n
	}
	return out
}

// readImport runs every uploaded file into st. After a problem the answer is sent and ok is false; failed is what
// someone reads when the file itself was fine.
func (s *Server) readImport(w http.ResponseWriter, r *http.Request, st *store.Store, imp importers.Importer, failed string, see func(store.Listen)) (total imported, ok bool) {
	total.Left = map[string]int{}
	mr, err := r.MultipartReader()
	if err != nil {
		jsonErr(w, 400, "Send the file as a form upload")
		return total, false
	}
	hidden, err := st.HeardToo()
	if err != nil {
		s.Log.Error("counting hidden listens", "err", err)
		jsonErr(w, 500, failed)
		return total, false
	}
	stop := func(file, say string, err error) {
		s.Log.Warn("import stopped", "source", imp.ID(), "added", total.Added, "preview", st != s.St, "err", err)
		out := map[string]any{"error": say, "code": 422, "file": file, "added": 0}
		if st == s.St {
			out["added"] = total.Added
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(422)
		_ = json.NewEncoder(w).Encode(out)
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil { // also between two files: what is in by then has to be told
			stop("", failed, err)
			return total, false
		}
		if part.FileName() == "" {
			continue
		}
		total.files++
		sum, err := importers.Run(st, imp, part, see)
		total.Read, total.Added, total.Skipped, total.Invalid = total.Read+sum.Read, total.Added+sum.Added, total.Skipped+sum.Skipped, total.Invalid+sum.Invalid
		for why, n := range sum.Left {
			total.Left[why] += n
		}
		if err != nil {
			say, wrong, tooBig := failed, new(importers.FormatError), new(http.MaxBytesError)
			if errors.As(err, &wrong) {
				say = wrong.Say
			} else if errors.As(err, &tooBig) {
				say = "These files are too large to import in one go. Choose fewer at a time"
			}
			stop(part.FileName(), say, err)
			return total, false
		}
	}
	if total.files == 0 {
		jsonErr(w, 400, "No file received")
		return total, false
	}
	now, err := st.HeardToo()
	if err != nil {
		s.Log.Error("counting hidden listens", "err", err)
	}
	total.kept = max(0, now-hidden)
	return total, true
}

func (s *Server) runImport(w http.ResponseWriter, r *http.Request) {
	imp, ok := importers.Get(r.PathValue("source"))
	if !ok {
		jsonErr(w, 404, "Unknown source")
		return
	}
	s.RestoreMu.RLock() // a restore must not swap the data while an import is writing
	defer s.RestoreMu.RUnlock()
	defer func() { s.forgetPicks(); s.Changed() }() // also when it stopped halfway
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	total, ok := s.readImport(w, r, s.St, imp, "Importing stopped halfway. Try again: what is already in is skipped", nil)
	if !ok {
		return
	}
	jsonOK(w, map[string]any{"files": total.files, "read": total.Read, "added": total.Added, "skipped": total.Skipped, "kept": total.kept, "invalid": total.Invalid, "left": total.left()})
}

// previewImport tells what an import would do. It really runs the import, on a copy of the database that is thrown
// away: that way every rule about duplicates, names and merges counts, and the library itself is not touched.
func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	const failed = "The preview failed. Nothing was imported"
	imp, ok := importers.Get(r.PathValue("source"))
	if !ok {
		jsonErr(w, 404, "Unknown source")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	s.previewMu.Lock() // one copy at a time
	defer s.previewMu.Unlock()
	st, drop, err := s.scratch()
	if err != nil {
		s.Log.Error("copy for an import preview", "err", err)
		jsonErr(w, 500, failed)
		return
	}
	defer drop()
	type example struct {
		Artist string `json:"artist"`
		Title  string `json:"title"`
		Album  string `json:"album"`
		TS     int64  `json:"ts"`
	}
	var first, last int64
	examples := []example{}
	artists, tracks, err := librarySize(st)
	if err != nil {
		s.Log.Error("import preview", "err", err)
		jsonErr(w, 500, failed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	total, ok := s.readImport(w, r, st, imp, failed, func(l store.Listen) {
		if first == 0 || l.TS < first {
			first = l.TS
		}
		last = max(last, l.TS)
		x := example{strings.Join(l.Artists, " · "), l.Track, l.Album, l.TS}
		if len(examples) < 5 && !slices.ContainsFunc(examples, func(y example) bool { return y.Artist == x.Artist && y.Title == x.Title }) {
			examples = append(examples, x)
		}
	})
	if !ok {
		return
	}
	moreArtists, moreTracks, err := librarySize(st)
	if err != nil {
		s.Log.Error("import preview", "err", err)
		jsonErr(w, 500, failed)
		return
	}
	jsonOK(w, map[string]any{"files": total.files, "added": total.Added, "skipped": total.Skipped, "kept": total.kept, "left": total.left(),
		"artists": moreArtists - artists, "tracks": moreTracks - tracks, "first": first, "last": last, "examples": examples})
}

// scratch opens a copy of the database to try something on. drop deletes it; Tidy does when the server stopped before that.
func (s *Server) scratch() (st *store.Store, drop func(), err error) {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, halfCopy+"preview.db")
	clean := func() {
		for _, end := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(path + end); err != nil && !os.IsNotExist(err) {
				s.Log.Error("deleting the copy of a preview failed", "err", err)
			}
		}
	}
	clean() // SQLite wants to make the file itself
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, path); err != nil {
		clean()
		return nil, nil, err
	}
	if st, err = store.Open(path); err != nil {
		clean()
		return nil, nil, err
	}
	return st, func() { st.Close(); clean() }, nil
}

// librarySize counts the artists and tracks someone listened to.
func librarySize(st *store.Store) (artists, tracks int, err error) {
	err = st.DB.QueryRow(`SELECT (SELECT count(DISTINCT artist_id) FROM track_artists WHERE track_id IN (SELECT track_id FROM listens)), (SELECT count(DISTINCT track_id) FROM listens)`).Scan(&artists, &tracks)
	return artists, tracks, err
}
