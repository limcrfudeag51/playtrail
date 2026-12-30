package server

import (
	"net/http"

	"playtrail/internal/store"
)

// merge handles POST /api/v1/{artists,albums,tracks}/{id}/merge: the item in the address goes into the other one.
func (s *Server) merge(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Into    int64
			Picture bool // keep the picture of the one that goes away
			Albums  bool // artists: also merge the albums both have
		}
		if !decode(w, r, &in) {
			return
		}
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		id, err := s.St.Merge(kind, pathID(r), in.Into, store.MergeOptions{Picture: in.Picture, Albums: in.Albums})
		if err != nil {
			s.curateErr(w, "merge "+kind, err)
			return
		}
		s.Changed()
		jsonOK(w, map[string]any{"ok": true, "into": in.Into, "merge": id})
	}
}

// previewMerge shows both sides before they are merged.
func (s *Server) previewMerge(w http.ResponseWriter, r *http.Request) {
	p, err := s.St.PreviewMerge(r.PathValue("kind"), int64(qInt(r, "a", 0)), int64(qInt(r, "b", 0)))
	if err != nil {
		s.curateErr(w, "merge preview", err)
		return
	}
	jsonOK(w, p)
}

// suggestMerges lists what may be the same as this artist or album.
func (s *Server) suggestMerges(w http.ResponseWriter, r *http.Request) {
	found, err := s.St.MergeSuggestions(r.PathValue("kind"), pathID(r))
	if err != nil {
		s.curateErr(w, "merge suggestions", err)
		return
	}
	jsonOK(w, found)
}

const mergePage = 30

// listMerges lists earlier merges, newest first: all of them, or with kind and into those that went into one item.
// total counts all of them, whatever is asked for.
func (s *Server) listMerges(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rows, err := s.St.Merges(q.Get("kind"), int64(qInt(r, "into", 0)), q.Get("q"), mergePage+1, max(0, qInt(r, "offset", 0)))
	total := 0
	if err == nil {
		total, err = s.St.MergeCount()
	}
	if err != nil {
		s.Log.Error("listing merges", "err", err)
		jsonErr(w, 500, "Loading failed")
		return
	}
	more := len(rows) > mergePage
	if more {
		rows = rows[:mergePage]
	}
	jsonOK(w, map[string]any{"items": rows, "more": more, "total": total})
}

func (s *Server) undoMerge(w http.ResponseWriter, r *http.Request) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	dir := ""
	if s.Art != nil {
		dir = s.Art.Dir
	}
	kind, id, err := s.St.UndoMerge(pathID(r), dir)
	if err != nil {
		s.curateErr(w, "undo merge", err)
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "kind": kind, "id": id})
}
