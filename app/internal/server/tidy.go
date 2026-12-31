package server

import (
	"database/sql"
	"errors"
	"fmt"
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

var safetyName = regexp.MustCompile(`^before-(?:merge|restore|artist-split)-(\d{8}-\d{6}\.\d{3})\.db$`)

// picturesOf ends the name of the folder with the pictures of a safety copy: all of them for a restore, only the ones that
// go away for a split.
const picturesOf = ".images"

// halfCopy starts the name of a safety copy that is not finished yet.
const halfCopy = ".tmp-copy-"

// safetyCopy saves the database as it is now and lets go of the oldest copies; why is "merge", "restore" or "artist-split".
func (s *Server) safetyCopy(why string) (path string, err error) {
	if path, err = s.saveCopy(why); err != nil {
		return "", err
	}
	s.tidyCopies(time.Now()) // only now: the new copy is there
	return path, nil
}

// splitCopy is the safety copy before splitting artists, with their own pictures: a split deletes those. Call
// done afterwards: it lets go of the oldest copies, or of this one when nothing was split.
func (s *Server) splitCopy(images ...string) (done func(split bool), err error) {
	path, err := s.saveCopy("artist-split")
	if err != nil {
		return nil, err
	}
	drop := func() error { return errors.Join(os.RemoveAll(path+picturesOf), os.Remove(path)) }
	for _, img := range images {
		if len(img) < 3 || filepath.Base(img) != img {
			continue
		}
		from := filepath.Join(s.Cfg.DataDir, "images", img[:2], img)
		if _, err := os.Stat(from); os.IsNotExist(err) {
			continue // it was gone already
		}
		if err := os.CopyFS(filepath.Join(path+picturesOf, img[:2], img), os.DirFS(from)); err != nil && !os.IsExist(err) {
			return nil, errors.Join(err, drop())
		}
	}
	return func(split bool) {
		if split {
			s.tidyCopies(time.Now())
		} else if err := drop(); err != nil {
			s.Log.Error("deleting a safety copy failed", "err", err)
		}
	}, nil
}

// saveCopy only saves. The copy gets its name once it is whole, so a half one never counts.
func (s *Server) saveCopy(why string) (path string, err error) {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "before-" + why + "-" + time.Now().Format(copyStamp) + ".db"
	half := filepath.Join(dir, halfCopy+name)
	defer os.Remove(half)
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, half); err != nil {
		return "", err
	}
	if err := wholeDB(half); err != nil {
		return "", err
	}
	path = filepath.Join(dir, name)
	return path, os.Rename(half, path)
}

// wholeDB checks a database that was just written, and makes sure it is on the disk.
var wholeDB = func(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var ok string
	if err := db.QueryRow(`PRAGMA quick_check(1)`).Scan(&ok); err != nil {
		return err
	}
	if ok != "ok" {
		return fmt.Errorf("the copy is damaged: %s", ok)
	}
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
		if err := errors.Join(os.RemoveAll(filepath.Join(dir, c.name+picturesOf)), os.Remove(filepath.Join(dir, c.name))); err != nil {
			s.Log.Error("deleting an old safety copy failed", "err", err)
		}
	}
}

// Tidy runs before the server answers its first request: it deletes old safety copies and what a backup or restore
// left behind when the server stopped halfway.
func (s *Server) Tidy() {
	if err := s.finishRestore(); err != nil {
		s.Log.Error("sorting out the pictures after a restore failed", "err", err)
	}
	s.tidyCopies(time.Now())
	s.dropOldPictures(time.Now())
	backups := filepath.Join(s.Cfg.DataDir, "backups")
	copies, _ := os.ReadDir(backups) // there may be none yet
	for _, f := range copies {
		if !strings.HasPrefix(f.Name(), halfCopy) {
			continue
		}
		if err := os.Remove(filepath.Join(backups, f.Name())); err != nil {
			s.Log.Error("deleting a half safety copy failed", "err", err)
		}
	}
	files, err := os.ReadDir(s.Cfg.DataDir)
	if err != nil {
		return
	}
	for _, f := range files {
		if f.IsDir() && (strings.HasPrefix(f.Name(), ".tmp-export-") || strings.HasPrefix(f.Name(), ".tmp-restore-") || strings.HasPrefix(f.Name(), stagedImages)) {
			if err := os.RemoveAll(filepath.Join(s.Cfg.DataDir, f.Name())); err != nil {
				s.Log.Error("deleting a leftover folder failed", "err", err)
			}
		}
	}
}

// A restore swaps the folder with pictures and the database one after the other. The database holds the name of the
// folder with the old pictures and of the safety copy they belong to, written along with the restored data. So when the
// server stops in between, the next start knows which pictures go with the database.
const (
	stagedImages = "images.staging-"
	beforeImages = "images.before-"
	restoring    = "restoring" // setting: "<folder with the old pictures> <safety copy>"
)

// finishRestore finishes or takes back a restore that was cut off.
func (s *Server) finishRestore() error {
	files, err := os.ReadDir(s.Cfg.DataDir)
	if err != nil {
		return err
	}
	at := func(name string) string { return filepath.Join(s.Cfg.DataDir, name) }
	now, saved, _ := strings.Cut(s.St.Setting(restoring, ""), " ")
	for _, f := range files {
		if !f.IsDir() || !strings.HasPrefix(f.Name(), beforeImages) {
			continue
		}
		if f.Name() == now { // the restored data is in: these belong to the safety copy
			err = os.Rename(at(now), filepath.Join(at("backups"), saved+picturesOf))
		} else { // it is not: put them back, and let Tidy delete the ones from the backup
			if err = os.Rename(at("images"), at(stagedImages+randToken(4))); err == nil || os.IsNotExist(err) {
				err = os.Rename(at(f.Name()), at("images"))
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		s.Log.Warn("a restore was cut off, its pictures are in place again", "restored", f.Name() == now)
	}
	if now == "" {
		return nil
	}
	return s.St.DeleteSetting(restoring)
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
			s.dropOldPictures(time.Now())
		}
	}
}
