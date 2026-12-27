package server

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"playtrail/internal/importers"
)

func (s *Server) routesAdmin(mux *http.ServeMux) {
	w := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, s.requireLogin(h, true)) }
	mux.HandleFunc("GET /api/v1/tokens", s.requireLogin(s.listTokens, false))
	w("POST /api/v1/tokens", s.createToken)
	w("DELETE /api/v1/tokens/{id}", s.deleteToken)
	mux.HandleFunc("GET /api/v1/navidrome", s.requireLogin(s.getNavidrome, false))
	w("POST /api/v1/navidrome", s.setNavidrome)
	w("DELETE /api/v1/navidrome", s.clearNavidrome)
	mux.HandleFunc("GET /api/v1/images", s.requireLogin(s.imageStatus, false))
	w("POST /api/v1/images/retry", s.imageRetry)
	w("POST /api/v1/images/recheck", s.imageRecheck)
	mux.HandleFunc("GET /api/v1/importers", s.requireLogin(s.listImporters, false))
	mux.HandleFunc("GET /api/v1/update", s.requireLogin(s.adminOnly(s.handleUpdate), false))
	w("POST /api/v1/import/{source}", s.runImport)
	w("POST /api/v1/export", s.exportAll)
	w("POST /api/v1/restore", s.restore)
	w("POST /api/v1/image/{kind}/{id}", s.setImage)
	w("POST /api/v1/artists/{id}/merge", s.mergeArtist)
	w("POST /api/v1/artists/{id}/split", s.splitArtist)
	w("POST /api/v1/artists/{id}/rename", s.rename("artist"))
	w("POST /api/v1/albums/{id}/rename", s.rename("album"))
	w("POST /api/v1/tracks/{id}/rename", s.rename("track"))
	w("POST /api/v1/albums/{id}/merge", s.mergeAlbum)
	mux.HandleFunc("GET /api/v1/duplicates", s.requireLogin(s.listDuplicates, false))
	w("POST /api/v1/duplicates/merge", s.mergeDuplicates)
	mux.HandleFunc("GET /api/v1/splits", s.requireLogin(s.listSplits, false))
	w("POST /api/v1/splits", s.splitChosen)
	w("POST /api/v1/splits/{id}/keep", s.keepWhole)
	w("DELETE /api/v1/listens/{track}/{ts}", s.deleteListen)
	w("POST /api/v1/password", s.changeOwnPassword)
	w("POST /api/v1/avatar", s.setAvatar)
	w("DELETE /api/v1/avatar", s.deleteAvatar)
	mux.HandleFunc("GET /api/v1/users", s.requireLogin(s.adminOnly(s.listUsers), false))
	w("POST /api/v1/users", s.adminOnly(s.addUser))
	w("POST /api/v1/users/{name}/password", s.adminOnly(s.setUserPassword))
	w("DELETE /api/v1/users/{name}", s.adminOnly(s.removeUser))
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.DB.Query(`SELECT id,label,created,coalesce(last_used,0) FROM tokens ORDER BY id`)
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, created, last int64
		var label string
		if rows.Scan(&id, &label, &created, &last) == nil {
			out = append(out, map[string]any{"id": id, "label": label, "created": created, "lastUsed": last})
		}
	}
	jsonOK(w, out)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var in struct{ Label string }
	if !decode(w, r, &in) {
		return
	}
	in.Label = strings.TrimSpace(in.Label)
	if len(in.Label) == 0 || len(in.Label) > 60 {
		jsonErr(w, 400, "Enter a name of 1 to 60 characters")
		return
	}
	var n int
	if s.St.DB.QueryRow(`SELECT count(*) FROM tokens`).Scan(&n) == nil && n >= 50 {
		jsonErr(w, 400, "You already have 50 keys; delete an old one first")
		return
	}
	tok := randToken(24)
	if _, err := s.St.DB.Exec(`INSERT INTO tokens(hash,label,created) VALUES(?,?,?)`, hashToken(tok), in.Label, time.Now().Unix()); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"token": tok, "label": in.Label})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	if _, err := s.St.DB.Exec(`DELETE FROM tokens WHERE id=?`, pathID(r)); err != nil {
		jsonErr(w, 500, "Deleting failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

func (s *Server) listImporters(w http.ResponseWriter, r *http.Request) {
	out := []map[string]string{}
	for _, i := range importers.All() {
		out = append(out, map[string]string{"id": i.ID(), "name": i.Name(), "hint": i.Hint()})
	}
	jsonOK(w, out)
}

func (s *Server) runImport(w http.ResponseWriter, r *http.Request) {
	imp, ok := importers.Get(r.PathValue("source"))
	if !ok {
		jsonErr(w, 404, "Unknown source")
		return
	}
	s.RestoreMu.RLock() // a restore must not swap the data while an import is writing
	defer s.RestoreMu.RUnlock()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	mr, err := r.MultipartReader()
	if err != nil {
		jsonErr(w, 400, "Send the file as a form upload")
		return
	}
	var total importers.Summary
	files := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			jsonErr(w, 400, "Upload failed")
			return
		}
		if part.FileName() == "" {
			continue
		}
		files++
		sum, err := importers.Run(s.St, imp, part)
		total.Read, total.Added, total.Skipped, total.Invalid = total.Read+sum.Read, total.Added+sum.Added, total.Skipped+sum.Skipped, total.Invalid+sum.Invalid
		if err != nil {
			s.Changed()
			jsonErr(w, 422, fmt.Sprintf("%s: %v (%d added up to that point)", part.FileName(), err, total.Added))
			return
		}
	}
	if files == 0 {
		jsonErr(w, 400, "No file received")
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"files": files, "read": total.Read, "added": total.Added, "skipped": total.Skipped, "invalid": total.Invalid})
}

// ---- backup & restore ----

const (
	backupVersion = 1
	maxBackupZip  = 8 << 30
	maxZipTotal   = 16 << 30
)

// maxZipFiles: every picture is four files, so this is room for some 125,000 pictures.
var maxZipFiles = 500_000

// pictureFiles calls each for every picture file, and stops when a backup with them could not be restored any more.
func (s *Server) pictureFiles(each func(path string, d os.DirEntry) error) error {
	n, size := 2, int64(0) // the manifest and the database
	return filepath.WalkDir(filepath.Join(s.Cfg.DataDir, "images"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		info, err := d.Info()
		if os.IsNotExist(err) {
			return nil // replaced just now
		} else if err != nil {
			return err
		}
		if n, size = n+1, size+info.Size(); n > maxZipFiles || size > maxBackupZip-1<<30 { // leaves 1 GB for the database
			return errTooLarge
		}
		return each(p, d)
	})
}

var errTooLarge = errors.New("this library has too many pictures for one backup file. Copy the data folder instead")

var tableCols = map[string]string{
	"artists":       "id,name,mbid,image,koito_id",
	"albums":        "id,title,mbid,image,various,koito_id",
	"tracks":        "id,title,album_id,mbid,duration,koito_id",
	"track_artists": "track_id,artist_id,is_primary",
	"album_artists": "album_id,artist_id,is_primary",
	"aliases":       "kind,key,item_id,alias,source,is_primary",
	"listens":       "track_id,ts,client,duration",
	"settings":      "k,v",
	"links":         "kind,item_id,spotify,tidal,apple_music",
	"artist_splits": "key,names",
	"album_years":   "album_id,year",
}

var restoreTables = []string{"artists", "albums", "tracks", "track_artists", "album_artists", "aliases", "listens", "settings", "links"}

// optionalTables may be missing in older back-ups; they are emptied and refilled only when present.
var optionalTables = []string{"artist_splits", "album_years"}

// resetTables hold state that points at the old data and must not survive a restore.
var resetTables = []string{"playing", "image_tries", "relay_queue", "unplayed"}

func scrubBackupDB(path string) error {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, q := range []string{
		`DELETE FROM sessions`,
		`DELETE FROM tokens`,
		`DELETE FROM users`,
		`DELETE FROM settings WHERE k LIKE 'subsonic\_%' ESCAPE '\'`,
		`VACUUM`, // without it the deleted rows stay readable in the file's free pages
	} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) exportAll(w http.ResponseWriter, r *http.Request) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	tmp, err := os.MkdirTemp(s.Cfg.DataDir, ".tmp-export-") // not /tmp: in Docker that is a small RAM disk
	if err != nil {
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, "playtrail.db")
	if _, err := s.St.DB.Exec(`VACUUM INTO ?`, snap); err != nil {
		s.Log.Error("export vacuum", "err", err)
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	if err := scrubBackupDB(snap); err != nil {
		s.Log.Error("export scrub", "err", err)
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	// a file that cannot be restored is worse than none: look before anything is sent
	if err := s.pictureFiles(func(string, os.DirEntry) error { return nil }); err != nil {
		if errors.Is(err, errTooLarge) {
			jsonErr(w, 422, "This library has too many pictures for one backup file. Copy the data folder instead")
			return
		}
		s.Log.Error("export images", "err", err)
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="playtrail-backup-`+time.Now().Format("2006-01-02")+`.zip"`)
	zw := zip.NewWriter(w)
	mf, err := zw.Create("manifest.json")
	if err != nil {
		s.Log.Error("export manifest", "err", err)
		return
	}
	if err := json.NewEncoder(mf).Encode(map[string]any{"app": "playtrail", "version": backupVersion, "created": time.Now().UTC().Format(time.RFC3339)}); err != nil {
		s.Log.Error("export manifest encode", "err", err)
		return
	}
	addFile := func(name, path string, method uint16) error {
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		fh := &zip.FileHeader{Name: name, Method: method}
		out, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		return err
	}
	if err := addFile("playtrail.db", snap, zip.Deflate); err != nil {
		s.Log.Error("export db", "err", err)
		return
	}
	if err := s.pictureFiles(func(p string, _ os.DirEntry) error {
		rel, err := filepath.Rel(s.Cfg.DataDir, p)
		if err != nil {
			return err
		}
		return addFile(filepath.ToSlash(rel), p, zip.Store)
	}); err != nil {
		s.Log.Error("export images", "err", err)
		return
	}
	if err := zw.Close(); err != nil {
		s.Log.Error("export close", "err", err)
	}
}

var errBackup = errors.New("this is not a valid Playtrail backup")

func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupZip)
	tmp, err := os.MkdirTemp(s.Cfg.DataDir, ".tmp-restore-") // the upload holds all pictures: far too big for a 64 MB /tmp
	if err != nil {
		jsonErr(w, 500, "Restoring failed")
		return
	}
	defer os.RemoveAll(tmp)
	mr, err := r.MultipartReader()
	if err != nil {
		jsonErr(w, 400, "Send the file as a form upload")
		return
	}
	part, err := mr.NextPart()
	if err != nil || part.FileName() == "" {
		jsonErr(w, 400, "No file received")
		return
	}
	zpath := filepath.Join(tmp, "in.zip")
	out, err := os.Create(zpath)
	if err != nil {
		jsonErr(w, 500, "Restoring failed")
		return
	}
	_, err = io.Copy(out, part)
	out.Close()
	if err != nil {
		jsonErr(w, 400, "Upload failed")
		return
	}
	s.RestoreMu.Lock()
	defer s.RestoreMu.Unlock()
	if s.Art != nil {
		defer s.Art.Replacing()()
	}
	err = s.FinishRestore()
	if left, _ := filepath.Glob(filepath.Join(s.Cfg.DataDir, swapPrefix+"*")); err != nil || len(left) > 0 {
		s.Log.Error("pictures of an earlier restore are still waiting", "err", err, "left", left)
		jsonErr(w, 500, "Restoring failed")
		return
	}
	n, err := s.applyBackup(r.Context(), zpath, tmp)
	if err != nil {
		code := 500
		if errors.Is(err, errBackup) {
			code = 422
		}
		jsonErr(w, code, err.Error())
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "listens": n})
}

func (s *Server) applyBackup(ctx context.Context, zpath, tmp string) (int, error) {
	zr, err := zip.OpenReader(zpath)
	if err != nil {
		return 0, errBackup
	}
	defer zr.Close()
	if len(zr.File) > maxZipFiles {
		return 0, fmt.Errorf("%w (too many files)", errBackup)
	}
	budget := int64(maxZipTotal)
	var hasManifest bool
	dbPath := filepath.Join(tmp, "playtrail.db")
	for _, f := range zr.File {
		switch {
		case f.Name == "manifest.json":
			rc, err := f.Open()
			if err != nil {
				return 0, errBackup
			}
			var m struct {
				App     string
				Version int
			}
			err = json.NewDecoder(io.LimitReader(rc, 1<<16)).Decode(&m)
			rc.Close()
			if err != nil || m.App != "playtrail" || m.Version != backupVersion {
				return 0, fmt.Errorf("%w (different version or app)", errBackup)
			}
			hasManifest = true
		case f.Name == "playtrail.db":
			if err := extract(f, dbPath, &budget); err != nil {
				return 0, err
			}
		}
	}
	if _, err := os.Stat(dbPath); err != nil || !hasManifest {
		return 0, errBackup
	}
	staging := filepath.Join(s.Cfg.DataDir, "images.staging-"+randToken(4))
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return 0, err
	}
	defer os.RemoveAll(staging)
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "images/") && !f.FileInfo().IsDir() {
			rel := strings.TrimPrefix(f.Name, "images/")
			dst := filepath.Join(staging, filepath.FromSlash(rel))
			if !strings.HasPrefix(dst, staging+string(os.PathSeparator)) {
				continue // zip-slip guard
			}
			if err := extract(f, dst, &budget); err != nil {
				return 0, err
			}
		}
	}
	// safety copy of the current state, kept in the data folder
	saved, err := s.safetyCopy("restore")
	if err != nil {
		return 0, fmt.Errorf("creating the safety copy failed: %w", err)
	}
	conn, err := s.St.DB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS r`, dbPath); err != nil {
		return 0, errBackup
	}
	// cleanup must not stop when the request is aborted: otherwise the connection goes back into the pool dirty
	defer conn.ExecContext(context.WithoutCancel(ctx), `DETACH DATABASE r`)
	var ok string
	if conn.QueryRowContext(ctx, `PRAGMA r.integrity_check`).Scan(&ok) != nil || ok != "ok" {
		return 0, fmt.Errorf("%w (database is damaged)", errBackup)
	}
	// the file comes from outside: a view in place of a table would run whatever query its maker put in it
	var views int
	if conn.QueryRowContext(ctx, `SELECT count(*) FROM r.sqlite_master WHERE type='view' OR sql LIKE 'CREATE VIRTUAL%'`).Scan(&views) != nil || views > 0 {
		return 0, errBackup
	}
	// a restore is the database and the pictures together: when one fails, both stay as they were
	stamp := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(saved), "before-restore-"), ".db")
	swap := &pictureSwap{images: filepath.Join(s.Cfg.DataDir, "images"), old: filepath.Join(s.Cfg.DataDir, swapPrefix+stamp), fresh: staging}
	n, err := replaceAll(ctx, conn, swap)
	if err != nil {
		return 0, err
	}
	if swap.had {
		if err := s.keepOldPictures(swap.old); err != nil {
			s.Log.Error("keeping the pictures of the safety copy failed", "err", err)
		}
	}
	return n, nil
}

func replaceAll(ctx context.Context, conn *sql.Conn, swap *pictureSwap) (int, error) {
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		return 0, err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys=ON`)
	// on disk for sure before the old pictures move away, also when the power fails
	if _, err := conn.ExecContext(ctx, `PRAGMA synchronous=FULL`); err != nil {
		return 0, err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA synchronous=NORMAL`)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// a back-up never holds the Navidrome link (it is scrubbed on export), so keep the current one
	// a temp table lives on as long as the connection; a failed earlier restore may have left one behind
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp.keep_settings`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE keep_settings AS SELECT k,v FROM main.settings WHERE k LIKE 'subsonic\_%' ESCAPE '\'`); err != nil {
		return 0, err
	}
	for _, t := range []string{"listens", "track_stats"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+t); err != nil {
			return 0, err
		}
	}
	for _, t := range restoreTables {
		if t != "listens" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+t); err != nil {
				return 0, err
			}
		}
	}
	for _, t := range resetTables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+t); err != nil {
			return 0, err
		}
	}
	for _, t := range optionalTables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+t); err != nil {
			return 0, err
		}
		var one int
		if tx.QueryRowContext(ctx, `SELECT 1 FROM r.sqlite_master WHERE type='table' AND name=?`, t).Scan(&one) == nil {
			cols := tableCols[t]
			if _, err := tx.ExecContext(ctx, `INSERT INTO main.`+t+`(`+cols+`) SELECT `+cols+` FROM r.`+t); err != nil {
				return 0, fmt.Errorf("%w: %s", errBackup, t)
			}
		}
	}
	for _, t := range restoreTables { // listens last: its trigger rebuilds track_stats
		if t == "listens" {
			continue
		}
		cols := tableCols[t]
		if _, err := tx.ExecContext(ctx, `INSERT INTO main.`+t+`(`+cols+`) SELECT `+cols+` FROM r.`+t); err != nil {
			return 0, fmt.Errorf("%w: %s", errBackup, t)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM main.settings WHERE k LIKE 'subsonic\_%' ESCAPE '\'`); err != nil { // a tampered back-up may hold one
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main.settings(k,v) SELECT k,v FROM temp.keep_settings`); err != nil {
		return 0, err
	}
	lCols := tableCols["listens"]
	if _, err := tx.ExecContext(ctx, `INSERT INTO main.listens(`+lCols+`) SELECT `+lCols+` FROM r.listens`); err != nil {
		return 0, fmt.Errorf("%w: listens", errBackup)
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE temp.keep_settings`); err != nil { // before Commit: afterwards tx can no longer run it
		return 0, err
	}
	var broken int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM pragma_foreign_key_check`).Scan(&broken); err != nil || broken > 0 {
		return 0, fmt.Errorf("%w (database is damaged)", errBackup)
	}
	var n int
	tx.QueryRowContext(ctx, `SELECT count(*) FROM main.listens`).Scan(&n)
	name := filepath.Base(swap.old)
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main.settings(k,v) VALUES(?,?)`, swapDone, name); err != nil {
		return 0, err
	}
	if err := swap.do(); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		tx.Rollback()
		if !swapSaved(context.WithoutCancel(ctx), conn, name) {
			return 0, errors.Join(err, swap.undo())
		}
	}
	return n, nil
}

func extract(f *zip.File, dst string, budget *int64) error {
	if *budget <= 0 {
		return fmt.Errorf("%w (too large)", errBackup)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	limit := min(*budget, int64(2<<30))
	n, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("%w (too large)", errBackup)
	}
	*budget -= n
	return nil
}
