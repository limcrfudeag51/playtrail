// Package migrate copies a Koito (SQLite) data folder into Playtrail. It never touches the source:
// the database is first copied to a temp dir and opened from there. Safe to run repeatedly.
package migrate

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"playtrail/internal/store"

	_ "modernc.org/sqlite"
)

// Result counts what one run copied.
type Result struct{ Artists, Albums, Tracks, Listens, Tokens, Images int }

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// OpenSource copies koito.db (+wal/shm) from koitoDataDir to a temp dir and opens that copy.
func OpenSource(koitoDataDir string) (*sql.DB, func(), error) {
	tmp, err := os.MkdirTemp("", "playtrail-koito-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := filepath.Join(koitoDataDir, "koito.db"+suffix)
		if _, err := os.Stat(src); err != nil {
			if suffix == "" {
				cleanup()
				return nil, nil, fmt.Errorf("no koito.db found in %s", koitoDataDir)
			}
			continue
		}
		if err := copyFile(src, filepath.Join(tmp, "koito.db"+suffix)); err != nil {
			cleanup()
			return nil, nil, err
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(tmp, "koito.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return db, func() { db.Close(); cleanup() }, nil
}

type idmap map[int64]int64

func loadMap(tx *sql.Tx, table string) (idmap, error) {
	m := idmap{}
	rows, err := tx.Query(`SELECT koito_id, id FROM ` + table + ` WHERE koito_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func nz(s sql.NullString) any {
	if s.Valid && s.String != "" {
		return s.String
	}
	return nil
}

// FromKoito imports everything. koitoDataDir holds koito.db and image_cache/; dataDir is Playtrail's data dir.
func FromKoito(dst *store.Store, koitoDataDir, dataDir string) (Result, error) {
	var res Result
	src, done, err := OpenSource(koitoDataDir)
	if err != nil {
		return res, err
	}
	defer done()
	// Playtrail migrates one person: listens and keys of several Koito users would end up in one account
	var users int
	if err = src.QueryRow(`SELECT COUNT(*) FROM (SELECT user_id FROM listens UNION SELECT user_id FROM api_keys)`).Scan(&users); err != nil {
		return res, err
	}
	if users > 1 {
		return res, fmt.Errorf("this Koito database has listens or API keys of %d users; Playtrail can only migrate one person. Delete the other users in Koito first, then migrate again", users)
	}
	tx, err := dst.DB.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	// artists, albums (Koito: "releases")
	if err = copyEntities(src, tx, "artists", `SELECT id,musicbrainz_id,image,0 FROM artists`, `
		INSERT INTO artists(name,mbid,image,koito_id) VALUES('',?,?,?)
		ON CONFLICT(koito_id) DO UPDATE SET mbid=excluded.mbid, image=coalesce(excluded.image,image)`, &res.Artists); err != nil {
		return res, fmt.Errorf("artists: %w", err)
	}
	if err = copyEntities(src, tx, "albums", `SELECT id,musicbrainz_id,image,various_artists FROM releases`, `
		INSERT INTO albums(title,mbid,image,various,koito_id) VALUES('',?,?,?,?)
		ON CONFLICT(koito_id) DO UPDATE SET mbid=excluded.mbid, image=excluded.image, various=excluded.various`, &res.Albums); err != nil {
		return res, fmt.Errorf("albums: %w", err)
	}
	am, _ := loadMap(tx, "artists")
	lm, _ := loadMap(tx, "albums")

	// tracks
	rows, err := src.Query(`SELECT id,musicbrainz_id,release_id,coalesce(duration,0) FROM tracks`)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var id, rel, dur int64
		var mb sql.NullString
		if err = rows.Scan(&id, &mb, &rel, &dur); err != nil {
			rows.Close()
			return res, err
		}
		if _, err = tx.Exec(`INSERT INTO tracks(title,album_id,mbid,duration,koito_id) VALUES('',?,?,?,?)
			ON CONFLICT(koito_id) DO UPDATE SET album_id=excluded.album_id, mbid=excluded.mbid, duration=excluded.duration`,
			lm[rel], nz(mb), dur, id); err != nil {
			rows.Close()
			return res, fmt.Errorf("track %d: %w", id, err)
		}
		res.Tracks++
	}
	rows.Close()
	tm, _ := loadMap(tx, "tracks")

	// aliases (+ set display names from the primary alias)
	for _, a := range []struct {
		kind, table, idcol string
		m                  idmap
		nameSQL            string
	}{
		{"artist", "artist_aliases", "artist_id", am, `UPDATE artists SET name=? WHERE id=?`},
		{"album", "release_aliases", "release_id", lm, `UPDATE albums SET title=? WHERE id=?`},
		{"track", "track_aliases", "track_id", tm, `UPDATE tracks SET title=? WHERE id=?`},
	} {
		r, err := src.Query(fmt.Sprintf(`SELECT %s,coalesce(alias,''),coalesce(source,''),is_primary FROM %s`, a.idcol, a.table))
		if err != nil {
			return res, err
		}
		for r.Next() {
			var id, p int64
			var alias, source string
			if err = r.Scan(&id, &alias, &source, &p); err != nil {
				r.Close()
				return res, err
			}
			nid, ok := a.m[id]
			if !ok {
				continue
			}
			if _, err = tx.Exec(`INSERT OR IGNORE INTO aliases(kind,item_id,alias,key,source,is_primary) VALUES(?,?,?,?,?,?)`,
				a.kind, nid, alias, store.Key(alias), source, p); err != nil {
				r.Close()
				return res, err
			}
			if p == 1 {
				if _, err = tx.Exec(a.nameSQL, alias, nid); err != nil {
					r.Close()
					return res, err
				}
			}
		}
		r.Close()
	}

	// links between artists/albums/tracks
	for _, l := range []struct {
		q, ins string
		x, y   idmap
	}{
		{`SELECT artist_id,track_id,is_primary FROM artist_tracks`, `INSERT OR IGNORE INTO track_artists(artist_id,track_id,is_primary) VALUES(?,?,?)`, am, tm},
		{`SELECT artist_id,release_id,is_primary FROM artist_releases`, `INSERT OR IGNORE INTO album_artists(artist_id,album_id,is_primary) VALUES(?,?,?)`, am, lm},
	} {
		r, err := src.Query(l.q)
		if err != nil {
			return res, err
		}
		for r.Next() {
			var a, b, p int64
			if err = r.Scan(&a, &b, &p); err != nil {
				r.Close()
				return res, err
			}
			if l.x[a] == 0 || l.y[b] == 0 {
				continue
			}
			if _, err = tx.Exec(l.ins, l.x[a], l.y[b], p); err != nil {
				r.Close()
				return res, err
			}
		}
		r.Close()
	}

	// listens: exact timestamps; (track, ts) is unique on both sides, so re-runs never duplicate
	// Koito's own SQLite schema has no duration_played (only some builds add it): then listens come over without a duration
	durCol := "NULL"
	var hasDur int
	if err := src.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('listens') WHERE name='duration_played'`).Scan(&hasDur); err != nil {
		return res, err
	}
	if hasDur > 0 {
		durCol = "duration_played"
	}
	r, err := src.Query(`SELECT track_id,listened_at,coalesce(client,''),` + durCol + ` FROM listens`)
	if err != nil {
		return res, err
	}
	for r.Next() {
		var t, ts int64
		var client string
		var dur sql.NullInt64
		if err = r.Scan(&t, &ts, &client, &dur); err != nil {
			r.Close()
			return res, err
		}
		var d any
		if dur.Valid {
			d = dur.Int64
		}
		if tm[t] == 0 {
			r.Close()
			return res, fmt.Errorf("listen refers to unknown track %d", t)
		}
		out, err := tx.Exec(`INSERT OR IGNORE INTO listens(track_id,ts,client,duration) VALUES(?,?,?,?)`, tm[t], ts, client, d)
		if err != nil {
			r.Close()
			return res, err
		}
		if n, _ := out.RowsAffected(); n > 0 {
			res.Listens++
		}
	}
	r.Close()

	// API keys: keep the same secret working, but store only its hash
	r, err = src.Query(`SELECT key,coalesce(label,''),created_at FROM api_keys`)
	if err != nil {
		return res, err
	}
	for r.Next() {
		var key, label string
		var created int64
		if err = r.Scan(&key, &label, &created); err != nil {
			r.Close()
			return res, err
		}
		h := sha256.Sum256([]byte(key))
		out, err := tx.Exec(`INSERT OR IGNORE INTO tokens(hash,label,created) VALUES(?,?,?)`, hex.EncodeToString(h[:]), label, created)
		if err != nil {
			r.Close()
			return res, err
		}
		if n, _ := out.RowsAffected(); n > 0 {
			res.Tokens++
		}
	}
	r.Close()

	if u := ""; src.QueryRow(`SELECT username FROM users ORDER BY id LIMIT 1`).Scan(&u) == nil && u != "" {
		if _, err = tx.Exec(`INSERT INTO settings(k,v) VALUES('username',?) ON CONFLICT(k) DO NOTHING`, u); err != nil {
			return res, err
		}
	}
	if err = tx.Commit(); err != nil {
		return res, err
	}
	res.Images, err = copyImages(src, koitoDataDir, dataDir)
	return res, err
}

func copyEntities(src *sql.DB, tx *sql.Tx, kind, q, ins string, n *int) error {
	rows, err := src.Query(q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, various int64
		var mb, img sql.NullString
		if err := rows.Scan(&id, &mb, &img, &various); err != nil {
			return err
		}
		args := []any{nz(mb), nz(img), id}
		if kind == "artists" && nz(mb) != nil { // an artist Playtrail already knows by its MusicBrainz ID becomes this Koito artist
			if _, err := tx.Exec(`UPDATE artists SET koito_id=? WHERE mbid=? AND koito_id IS NULL`, id, mb.String); err != nil {
				return fmt.Errorf("id %d: %w", id, err)
			}
		}
		if kind == "albums" { // albums carry the extra "various artists" flag
			args = []any{nz(mb), nz(img), various, id}
		}
		if _, err := tx.Exec(ins, args...); err != nil {
			return fmt.Errorf("id %d: %w", id, err)
		}
		*n++
	}
	return rows.Err()
}

// copyImages copies image_cache/<xx>/<uuid>/ for every referenced image; existing files are kept.
func copyImages(src *sql.DB, koitoDataDir, dataDir string) (int, error) {
	n := 0
	for _, q := range []string{`SELECT image FROM artists WHERE image IS NOT NULL`, `SELECT image FROM releases WHERE image IS NOT NULL`} {
		rows, err := src.Query(q)
		if err != nil {
			return n, err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return n, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			if len(id) < 3 || filepath.Base(id) != id {
				continue
			}
			from := filepath.Join(koitoDataDir, "image_cache", id[:2], id)
			files, err := os.ReadDir(from)
			if err != nil {
				continue // Koito also kept images that were never downloaded
			}
			for _, f := range files {
				to := filepath.Join(dataDir, "images", id[:2], id, f.Name())
				if _, err := os.Stat(to); err == nil {
					continue
				}
				if err := copyFile(filepath.Join(from, f.Name()), to); err != nil {
					return n, err
				}
				n++
			}
		}
	}
	return n, nil
}
