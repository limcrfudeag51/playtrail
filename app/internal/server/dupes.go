package server

import (
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// listDuplicates shows what looks double, so the owner can pick what to merge.
func (s *Server) listDuplicates(w http.ResponseWriter, r *http.Request) {
	d, err := s.St.FindDuplicates()
	if err != nil {
		s.Log.Error("finding duplicates", "err", err)
		jsonErr(w, 500, "Finding duplicates failed")
		return
	}
	jsonOK(w, d)
}

// mergeDuplicates merges groups of one kind: the first id of a group is kept, the rest is merged into it.
// A safety copy of the database goes into backups/ first. Groups that no longer exist are skipped.
func (s *Server) mergeDuplicates(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string
		Groups [][]int64
	}
	if !decode(w, r, &in) {
		return
	}
	merge := map[string]func(from, into int64) error{"artist": s.St.MergeArtists, "album": s.St.MergeAlbums, "track": s.St.MergeTracks}[in.Kind]
	if merge == nil || len(in.Groups) == 0 || len(in.Groups) > 1000 {
		jsonErr(w, 400, "This is not possible")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	bdir := filepath.Join(s.Cfg.DataDir, "backups")
	os.MkdirAll(bdir, 0o755)
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, filepath.Join(bdir, "before-merge-"+time.Now().Format("20060102-150405.000")+".db")); err != nil {
		s.Log.Error("safety copy before merge", "err", err)
		jsonErr(w, 500, "Creating the safety copy failed, nothing was merged")
		return
	}
	merged, skipped := 0, 0
	for _, g := range in.Groups {
		if len(g) < 2 || len(g) > 50 {
			skipped++
			continue
		}
		for _, from := range g[1:] {
			img := ""
			if in.Kind != "track" {
				img = s.St.Image(in.Kind, from)
			}
			if err := merge(from, g[0]); err != nil {
				skipped++
				continue
			}
			merged++
			if img != "" && s.Art != nil {
				s.St.DeleteUnreferencedImage(s.Art.Dir, img)
			}
		}
	}
	if merged > 0 {
		s.Changed()
	}
	jsonOK(w, map[string]any{"merged": merged, "skipped": skipped})
}
