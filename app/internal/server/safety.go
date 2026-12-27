package server

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Merging, splitting and restoring first save the database in backups/. A restore keeps the pictures of before in a
// folder next to that copy, only for the newest few: they can be large.
const (
	picturesOf   = ".images"
	keepPictures = 3
	swapPrefix   = "images.restoring-" // the old pictures while a restore is busy, followed by the time stamp of the safety copy
	swapDone     = "restored_pictures" // setting written together with the restored database: the swap that belongs to it
)

var rename = os.Rename // tests let it fail

// safetyCopy saves the database as it is now; why is "merge", "restore" or "artist-split".
func (s *Server) safetyCopy(why string) (path string, err error) {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path = filepath.Join(dir, "before-"+why+"-"+time.Now().Format("20060102-150405.000")+".db")
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, path); err != nil {
		os.Remove(path) // half a copy is no copy
		return "", err
	}
	return path, nil
}

// pictureSwap puts the restored pictures in place and can still take that back.
type pictureSwap struct {
	images, old, fresh string // the folder in use, where the old one waits, and the restored one
	had                bool   // there were old pictures
}

func (p *pictureSwap) do() error {
	switch err := rename(p.images, p.old); {
	case err == nil:
		p.had = true
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if err := rename(p.fresh, p.images); err != nil {
		return errors.Join(err, p.undo())
	}
	return nil
}

func (p *pictureSwap) undo() error {
	if !p.had {
		return nil // nothing refers to the new ones
	}
	if err := os.RemoveAll(p.images); err != nil {
		return err
	}
	p.had = false
	return rename(p.old, p.images)
}

// keepOldPictures puts the pictures of before a restore next to its safety copy, and drops those of older restores.
func (s *Server) keepOldPictures(old string) error {
	dir := filepath.Join(s.Cfg.DataDir, "backups")
	stamp := strings.TrimPrefix(filepath.Base(old), swapPrefix)
	if err := rename(old, filepath.Join(dir, "before-restore-"+stamp+".db"+picturesOf)); err != nil {
		return err
	}
	kept, err := filepath.Glob(filepath.Join(dir, "before-restore-*.db"+picturesOf))
	slices.Sort(kept) // the name holds the time
	for len(kept) > keepPictures {
		err = errors.Join(err, os.RemoveAll(kept[0]))
		kept = kept[1:]
	}
	return err
}

// FinishRestore runs before anything reads the pictures. When the server stopped during a restore, the database
// tells which pictures belong to it: the restored ones, or those of before.
func (s *Server) FinishRestore() error {
	left, err := filepath.Glob(filepath.Join(s.Cfg.DataDir, swapPrefix+"*"))
	for _, old := range left {
		if s.St.Setting(swapDone, "") == filepath.Base(old) {
			if e := s.keepOldPictures(old); e != nil { // they only wait; what is in use is right
				s.Log.Error("keeping the pictures of the safety copy failed", "err", e)
			}
			continue
		}
		p := pictureSwap{images: filepath.Join(s.Cfg.DataDir, "images"), old: old, had: true}
		err = errors.Join(err, p.undo())
	}
	return err
}

// swapSaved: the restored database was saved, whatever the commit answered.
func swapSaved(ctx context.Context, conn *sql.Conn, name string) bool {
	var v string
	return conn.QueryRowContext(ctx, `SELECT v FROM main.settings WHERE k=?`, swapDone).Scan(&v) == nil && v == name
}
