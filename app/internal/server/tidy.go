package server

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Merging and restoring first save the whole database in backups/, so they can be undone. Those copies hold everything,
// also what is deleted later, so only the newest few are kept and none for longer than a month.
const (
	keepCopies = 3
	keepFor    = 30 * 24 * time.Hour
	copyStamp  = "20060102-150405.000"
)

var safetyName = regexp.MustCompile(`^before-(?:merge|restore)-(\d{8}-\d{6}\.\d{3})\.db$`)

// safetyCopy saves the database as it is now; why is "merge" or "restore".
func (s *Server) safetyCopy(why string) error {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, filepath.Join(dir, "before-"+why+"-"+time.Now().Format(copyStamp)+".db")); err != nil {
		return err
	}
	s.tidyCopies(time.Now()) // only now: the new copy is there
	return nil
}

// tidyCopies deletes the safety copies that are no longer kept. Other files in the folder are left alone.
func (s *Server) tidyCopies(now time.Time) {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	files, err := os.ReadDir(dir)
	if err != nil {
		return // no copies yet
	}
	type old struct {
		name string
		at   time.Time
	}
	var copies []old
	for _, f := range files {
		if m := safetyName.FindStringSubmatch(f.Name()); m != nil && f.Type().IsRegular() {
			if at, err := time.ParseInLocation(copyStamp, m[1], time.Local); err == nil {
				copies = append(copies, old{f.Name(), at})
			}
		}
	}
	slices.SortFunc(copies, func(a, b old) int { return b.at.Compare(a.at) }) // newest first
	for i, c := range copies {
		if i < keepCopies && now.Sub(c.at) < keepFor {
			continue
		}
		if err := os.Remove(filepath.Join(dir, c.name)); err != nil {
			s.Log.Error("deleting an old safety copy failed", "err", err)
		}
	}
}

// Tidy runs before the server answers its first request: it deletes old safety copies and what a backup or restore
// left behind when the server stopped halfway.
func (s *Server) Tidy() {
	s.tidyCopies(time.Now())
	files, err := os.ReadDir(s.Cfg.DataDir)
	if err != nil {
		return
	}
	for _, f := range files {
		if f.IsDir() && (strings.HasPrefix(f.Name(), ".tmp-export-") || strings.HasPrefix(f.Name(), ".tmp-restore-")) {
			if err := os.RemoveAll(filepath.Join(s.Cfg.DataDir, f.Name())); err != nil {
				s.Log.Error("deleting a leftover folder failed", "err", err)
			}
		}
	}
}

// RunTidy keeps doing that for a server that runs for months.
func (s *Server) RunTidy(stop <-chan struct{}) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.tidyCopies(time.Now())
		}
	}
}
