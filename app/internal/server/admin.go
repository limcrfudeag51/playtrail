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
	mux.HandleFunc("GET /api/v1/settings", s.requireLogin(s.allSettings(mux), false))
	mux.HandleFunc("GET /api/v1/tokens", s.requireLogin(s.listTokens, false))
	w("POST /api/v1/tokens", s.createToken)
	w("DELETE /api/v1/tokens/{id}", s.deleteToken)
	mux.HandleFunc("GET /api/v1/navidrome", s.requireLogin(s.getNavidrome, false))
	w("POST /api/v1/navidrome", s.setNavidrome)
	w("POST /api/v1/navidrome/now", s.navidromeNow)
	w("DELETE /api/v1/navidrome", s.clearNavidrome)
	mux.HandleFunc("GET /api/v1/jellyfin", s.requireLogin(s.getJellyfin, false))
	w("POST /api/v1/jellyfin", s.setJellyfin)
	w("POST /api/v1/jellyfin/now", s.jellyfinNow)
	w("DELETE /api/v1/jellyfin", s.clearJellyfin)
	for _, f := range followers {
		mux.HandleFunc("GET /api/v1/follow/"+f.path, s.requireLogin(s.getFollow(f), false))
		w("POST /api/v1/follow/"+f.path, s.setFollow(f))
		w("POST /api/v1/follow/"+f.path+"/now", s.followNow(f))
		w("DELETE /api/v1/follow/"+f.path, s.clearFollow(f))
	}
	mux.HandleFunc("GET /api/v1/privacy", s.requireLogin(s.getPrivacy, false))
	w("POST /api/v1/privacy", s.setPrivacy)
	mux.HandleFunc("GET /api/v1/images", s.requireLogin(s.imageStatus, false))
	mux.HandleFunc("GET /api/v1/images/items", s.requireLogin(s.pictureItems, false))
	mux.HandleFunc("GET /api/v1/images/suggested/{id}", s.requireLogin(s.suggested, false))
	mux.HandleFunc("GET /api/v1/image/{kind}/{id}/suggestions", s.requireLogin(s.suggestions, false))
	w("POST /api/v1/images/retry", s.imageRetry)
	w("POST /api/v1/images/recheck", s.imageRecheck)
	mux.HandleFunc("GET /api/v1/importers", s.requireLogin(s.listImporters, false))
	mux.HandleFunc("GET /api/v1/update", s.requireLogin(s.adminOnly(s.handleUpdate), false))
	w("POST /api/v1/import/{source}", s.runImport)
	w("POST /api/v1/import/{source}/preview", s.previewImport)
	w("POST /api/v1/export", s.exportAll)
	w("POST /api/v1/export/listens", s.exportListens)
	w("POST /api/v1/restore", s.restore)
	w("POST /api/v1/image/{kind}/{id}", s.setImage)
	w("POST /api/v1/artists/{id}/merge", s.merge("artist"))
	w("POST /api/v1/artists/{id}/split", s.splitArtist)
	w("POST /api/v1/artists/{id}/rename", s.rename("artist"))
	w("POST /api/v1/albums/{id}/rename", s.rename("album"))
	w("POST /api/v1/tracks/{id}/rename", s.rename("track"))
	w("POST /api/v1/tracks/{id}/merge", s.merge("track"))
	w("POST /api/v1/albums/{id}/merge", s.merge("album"))
	mux.HandleFunc("GET /api/v1/duplicates", s.requireLogin(s.listDuplicates, false))
	w("POST /api/v1/duplicates/merge", s.mergeDuplicates)
	w("POST /api/v1/duplicates/apart", s.notDuplicates)
	mux.HandleFunc("GET /api/v1/merge/{kind}", s.requireLogin(s.previewMerge, false))
	mux.HandleFunc("GET /api/v1/merge/{kind}/{id}/suggestions", s.requireLogin(s.suggestMerges, false))
	mux.HandleFunc("GET /api/v1/merges", s.requireLogin(s.listMerges, false))
	w("POST /api/v1/merges/{id}/undo", s.undoMerge)
	mux.HandleFunc("GET /api/v1/splits", s.requireLogin(s.listSplits, false))
	w("POST /api/v1/splits", s.splitChosen)
	w("POST /api/v1/splits/{id}/keep", s.keepWhole)
	w("DELETE /api/v1/listens/{track}/{ts}", s.deleteListen)
	w("POST /api/v1/password", s.changeOwnPassword)
	mux.HandleFunc("GET /api/v1/sessions", s.requireLogin(s.listSessions, false))
	w("DELETE /api/v1/sessions", s.endOtherSessions)
	w("DELETE /api/v1/sessions/{id}", s.endSession)
	w("POST /api/v1/home-grids", s.setHomeGrids)
	w("DELETE /api/v1/home-grids", s.clearHomeGrids)
	w("POST /api/v1/avatar", s.setAvatar)
	w("DELETE /api/v1/avatar", s.deleteAvatar)
	mux.HandleFunc("GET /api/v1/users", s.requireLogin(s.adminOnly(s.listUsers), false))
	w("POST /api/v1/users", s.adminOnly(s.addUser))
	w("POST /api/v1/users/{name}/password", s.adminOnly(s.setUserPassword))
	w("DELETE /api/v1/users/{name}", s.adminOnly(s.removeUser))
	w("DELETE /api/v1/users/removed/{id}", s.adminOnly(s.eraseRemoved))
	w("DELETE /api/v1/2fa/{name}", s.adminOnly(s.resetUserTwoFactor))
	mux.HandleFunc("GET /api/v1/2fa", s.requireLogin(s.getTwoFactor, false))
	w("POST /api/v1/2fa/setup", s.setupTwoFactor)
	w("POST /api/v1/2fa/prove", s.proveTwoFactor)
	w("POST /api/v1/2fa/on", s.startTwoFactor)
	w("POST /api/v1/2fa/codes", s.renewRecoveryCodes)
	w("POST /api/v1/2fa/off", s.stopTwoFactor)
	mux.HandleFunc("GET /api/v1/oidc", s.requireLogin(s.getOIDC, false))
	w("POST /api/v1/oidc/link", s.oidcLink)
	w("DELETE /api/v1/oidc/link", s.oidcUnlink)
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
	"merges":        "id,grp,at,kind,from_id,into_id,from_name,into_name,sub,plays,from_image,into_image,data",
	"merge_items":   "merge_id,kind,item_id,kept",
	"heard_as":      "track_id,ts,sent",
	"heard_too":     "track_id,ts,name,at,near,client,sent",
	"later_credits": "kind,item_id,artist_id",
	"not_dupes":     "kind,a,b",
	"loved":         "artist_key,title_key,artist,title,at,want",
	"loved_on":      "service,artist_key,title_key,at,sent,seen",
}

var restoreTables = []string{"artists", "albums", "tracks", "track_artists", "album_artists", "aliases", "listens", "settings", "links"}

// optionalTables may be missing in older back-ups; they are emptied and refilled only when present.
var optionalTables = []string{"artist_splits", "album_years", "merges", "merge_items", "heard_as", "heard_too", "later_credits", "not_dupes", "loved", "loved_on"}

// resetTables hold state that points at the old data and must not survive a restore.
var resetTables = []string{"playing", "image_tries", "relay_queue", "unplayed"}

// Private settings stay on this server: a backup leaves them out, and a restore keeps the ones that are here.
const privateSettings = `(k LIKE 'subsonic\_%' ESCAPE '\' OR k LIKE 'jellyfin\_%' ESCAPE '\' OR k IN ('follow_fm_key','follow_fm_secret','follow_fm_session') OR k LIKE 'out\_last:%' ESCAPE '\')`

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
		`DELETE FROM twofactor`,
		`DELETE FROM recovery_codes`,
		`DELETE FROM oidc_links`,
		`DELETE FROM settings WHERE ` + privateSettings,
		`VACUUM`, // without it the deleted rows stay readable in the file's free pages
	} {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) exportAll(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string } // optional: locks the file
	if r.ContentLength != 0 && !decode(w, r, &in) {
		return
	}
	if len(in.Password) > maxBackupPassword { // restore reads no more than this
		jsonErr(w, 400, "Invalid input")
		return
	}
	if in.Password != "" && isWeakPassword(in.Password) {
		jsonErr(w, 400, passwordRule)
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	tmp, err := os.MkdirTemp(s.Cfg.DataDir, ".tmp-export-") // not /tmp: in Docker that is a small RAM disk
	if err != nil {
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	defer os.RemoveAll(tmp)
	defer s.St.HoldImages(filepath.Join(s.Cfg.DataDir, "images"))() // what the copy below refers to must still be there when it is its turn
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
	var pictures []string
	if err := s.pictureFiles(func(p string, _ os.DirEntry) error { pictures = append(pictures, p); return nil }); err != nil {
		if errors.Is(err, errTooLarge) {
			jsonErr(w, 422, "This library has too many pictures for one backup file. Copy the data folder instead")
			return
		}
		s.Log.Error("export images", "err", err)
		jsonErr(w, 500, "Creating the backup failed")
		return
	}
	name, kind := "playtrail-backup-"+time.Now().Format("2006-01-02")+".zip", "application/zip"
	if in.Password != "" {
		name, kind = name+".age", "application/octet-stream"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	var dst io.Writer = w
	var sealed io.WriteCloser
	if in.Password != "" {
		if sealed, err = seal(w, in.Password); err != nil {
			s.Log.Error("export encrypt", "err", err)
			w.Header().Del("Content-Disposition")
			jsonErr(w, 500, "Creating the backup failed")
			return
		}
		dst = sealed
	}
	// the answer has begun: only cutting it off tells the browser that this file is no good
	broken := func(what string, err error) {
		s.Log.Error("export "+what, "err", err)
		panic(http.ErrAbortHandler)
	}
	zw := zip.NewWriter(dst)
	mf, err := zw.Create("manifest.json")
	if err != nil {
		broken("manifest", err)
	}
	if err := json.NewEncoder(mf).Encode(map[string]any{"app": "playtrail", "version": backupVersion, "created": time.Now().UTC().Format(time.RFC3339)}); err != nil {
		broken("manifest", err)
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
		broken("db", err)
	}
	for _, p := range pictures {
		rel, err := filepath.Rel(s.Cfg.DataDir, p)
		if err == nil {
			err = addFile(filepath.ToSlash(rel), p, zip.Store)
		}
		if err != nil && !os.IsNotExist(err) { // one that nothing used: those can go at any time
			broken("images", err)
		}
	}
	if err := zw.Close(); err != nil {
		broken("close", err)
	}
	if sealed != nil {
		if err := sealed.Close(); err != nil {
			broken("close", err)
		}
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
	password := ""
	part, err := mr.NextPart()
	if err == nil && part.FormName() == "password" { // comes before the file
		var b []byte
		if b, err = io.ReadAll(io.LimitReader(part, maxBackupPassword)); err == nil {
			password = string(b)
			part, err = mr.NextPart()
		}
	}
	if err != nil || part.FileName() == "" {
		jsonErr(w, 400, "No file received")
		return
	}
	src, err := unseal(part, password)
	if err != nil {
		backupRefused(w, err)
		return
	}
	zpath := filepath.Join(tmp, "in.zip")
	out, err := os.Create(zpath)
	if err != nil {
		jsonErr(w, 500, "Restoring failed")
		return
	}
	_, err = io.Copy(out, src)
	out.Close()
	if errors.Is(err, errDamaged) {
		backupRefused(w, err)
		return
	}
	if err != nil {
		jsonErr(w, 400, "Upload failed")
		return
	}
	s.RestoreMu.Lock()
	defer s.RestoreMu.Unlock()
	n, err := s.replaceWith(r.Context(), zpath, tmp)
	if err != nil {
		code := 500
		if errors.Is(err, errBackup) {
			code = 422
		}
		jsonErr(w, code, err.Error())
		return
	}
	missing := 0 // pictures the backup names but does not have: they are looked for again
	if s.Art != nil {
		missing = s.Art.RepairBroken()
	}
	s.heartsList.Clear()
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "listens": n, "missing": missing})
}

// replaceWith puts a backup in place of what is here, while no picture is being looked for.
func (s *Server) replaceWith(ctx context.Context, zpath, tmp string) (int, error) {
	if s.Art != nil {
		defer s.Art.Replacing()()
	}
	n, err := s.applyBackup(ctx, zpath, tmp)
	if err != nil {
		return 0, err
	}
	if err := s.St.KeepCovers(); err != nil { // an older backup does not say which covers someone chose
		s.Log.Error("keeping the covers failed", "err", err)
	}
	return n, nil
}

// backupRefused answers when a backup with a password cannot be opened; need tells the page to ask for the password.
func backupRefused(w http.ResponseWriter, err error) {
	need := ""
	if errors.Is(err, errNeedPassword) || errors.Is(err, errWrongPassword) {
		need = "password"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(422)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "code": 422, "need": need})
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
	staging := filepath.Join(s.Cfg.DataDir, stagedImages+randToken(4))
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
	if err := s.finishRestore(); err != nil { // an earlier one can have left its pictures behind
		return 0, err
	}
	// safety copy of the current state, kept in the data folder. Older ones only go once this backup turned out to be good
	saved, err := s.saveCopy("restore")
	if err != nil {
		return 0, fmt.Errorf("creating the safety copy failed: %w", err)
	}
	imagesDir := filepath.Join(s.Cfg.DataDir, "images")
	prevImages := filepath.Join(s.Cfg.DataDir, beforeImages+randToken(4))
	hadImages, swapped := false, false
	// the folders change places while the database can still go back, so both are the new ones or both the old ones
	n, err := replaceAll(ctx, conn, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main.settings(k,v) VALUES(?,?)`, restoring, filepath.Base(prevImages)+" "+filepath.Base(saved)); err != nil {
			return err
		}
		if err := rename(imagesDir, prevImages); err == nil {
			hadImages = true
		} else if !os.IsNotExist(err) {
			return err
		}
		err := rename(staging, imagesDir)
		swapped = err == nil
		return err
	})
	if err != nil {
		var back error
		if swapped {
			back = os.Rename(imagesDir, staging)
		}
		if hadImages {
			back = errors.Join(back, os.Rename(prevImages, imagesDir))
		}
		if back != nil {
			s.Log.Error("putting the pictures back failed", "err", back, "folder", prevImages)
		}
		_ = os.Remove(saved) // nothing changed
		return 0, err
	}
	if hadImages { // the safety copy needs its pictures too; it goes away together with them
		if err := os.Rename(prevImages, saved+picturesOf); err != nil {
			s.Log.Error("keeping the pictures of the safety copy failed", "err", err, "folder", prevImages)
			return n, nil // the next start tries again
		}
	}
	if err := s.St.DeleteSetting(restoring); err != nil {
		s.Log.Error("finishing the restore failed", "err", err)
	}
	s.tidyCopies(time.Now())
	return n, nil
}

// rename is os.Rename; a test lets it fail.
var rename = os.Rename

// replaceAll puts the data of the attached backup in place of what is here. last runs right before it becomes final.
func replaceAll(ctx context.Context, conn *sql.Conn, last func(*sql.Tx) error) (int, error) {
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		return 0, err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys=ON`)
	// the pictures move right after this: by then it has to be on the disk, also when the power goes out
	if _, err := conn.ExecContext(ctx, `PRAGMA synchronous=FULL`); err != nil {
		return 0, err
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA synchronous=NORMAL`)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// a back-up never holds the private settings (they are scrubbed on export), so keep the current ones. What is switched
	// off in Settings → Privacy stays off as well: a restore may switch more off, never on.
	// a temp table lives on as long as the connection; a failed earlier restore may have left one behind
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS temp.keep_settings`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE keep_settings AS SELECT k,v FROM main.settings WHERE k LIKE 'out\_off%' ESCAPE '\' OR `+privateSettings); err != nil {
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM main.settings WHERE `+privateSettings); err != nil { // a tampered back-up may hold one
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO main.settings(k,v) SELECT k,v FROM temp.keep_settings`); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM main.settings WHERE k IN (?,?,?)`, fmSession, navidromeHearts().pre+"_send", jellyfinHearts().pre+"_send"); err != nil { // hearts of the back-up go nowhere until you allow it again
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
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM main.listens`).Scan(&n); err != nil {
		return 0, err
	}
	if err := last(tx); err != nil {
		return 0, err
	}
	return n, tx.Commit()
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
