package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// UserError is an error message that is safe to show directly to the user (HTTP 400).
type UserError string

func (e UserError) Error() string { return string(e) }

// renameKinds holds, per kind, its table and name column, the query that finds another item a scrobble
// with that name would land on (?1 key, ?2 id), and the error for that case.
var renameKinds = map[string]struct{ table, col, clash, taken string }{
	"artist": {"artists", "name", `SELECT item_id FROM aliases WHERE kind='artist' AND key=?1 AND item_id!=?2 LIMIT 1`,
		"Another artist already has this name; use Merge instead"},
	"album": {"albums", "title", `SELECT a.item_id FROM aliases a JOIN album_artists x ON x.album_id=a.item_id WHERE a.kind='album' AND a.key=?1 AND a.item_id!=?2
		AND x.artist_id IN (SELECT artist_id FROM album_artists WHERE album_id=?2) LIMIT 1`, "Another album by this artist already has this name; use Merge instead"},
	"track": {"tracks", "title", `SELECT a.item_id FROM aliases a JOIN tracks t ON t.id=a.item_id WHERE a.kind='track' AND a.key=?1 AND a.item_id!=?2
		AND t.album_id=(SELECT album_id FROM tracks WHERE id=?2) LIMIT 1`, "Another track on this album already has this name"},
}

// Rename gives an artist, album or track a new name. The old spelling stays an alias, so later scrobbles
// with it still land here. A name that would clash with another item is refused: that is a merge.
func (s *Store) Rename(kind string, id int64, name string) error {
	k, ok := renameKinds[kind]
	if !ok {
		return UserError(fmt.Sprintf("unknown kind: %s", kind))
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || len(name) > 120 {
		return UserError("Enter a name of 1 to 120 characters")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var other int64
	if err := tx.QueryRow(k.clash, Key(name), id).Scan(&other); err == nil {
		return UserError(k.taken)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if r, err := tx.Exec(`UPDATE `+k.table+` SET `+k.col+`=? WHERE id=?`, name, id); err != nil {
		return err
	} else if n, _ := r.RowsAffected(); n != 1 {
		return UserError("Not found")
	}
	if err := addAlias(tx, kind, id, name, "manual", true); err != nil {
		return err
	}
	if err := keepUnplayed(tx, kind, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SplitArtist turns one combined artist ("A, B") into separate artists and remembers the rule,
// so later scrobbles of the combined name are split the same way. Returns the new artist ids.
func (s *Store) SplitArtist(id int64, names []string) ([]int64, error) {
	var clean []string
	seen := map[string]bool{}
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" && len(n) <= 120 && !seen[Key(n)] {
			seen[Key(n)] = true
			clean = append(clean, n)
		}
	}
	if len(clean) < 2 || len(clean) > 8 {
		return nil, UserError("enter 2 to 8 names")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var old string
	if err := tx.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&old); errors.Is(err, sql.ErrNoRows) {
		return nil, UserError("artist not found")
	} else if err != nil {
		return nil, err
	}
	var merged bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges WHERE kind='artist' AND into_id=?)`, id).Scan(&merged); err != nil {
		return nil, err
	}
	if merged { // otherwise that merge could never be undone
		return nil, UserError("Another artist was merged into this one. Undo that merge first, then split")
	}
	ids := make([]int64, len(clean))
	for i, n := range clean {
		if ids[i], err = findOrCreateArtist(tx, n, ""); err != nil {
			return nil, err
		}
		if ids[i] == id {
			return nil, UserError("one of the names is the current artist itself")
		}
	}
	for i, nid := range ids {
		// a merge this artist is named in can still be undone: remember who took its place, and which credits came later
		if _, err := tx.Exec(`INSERT OR IGNORE INTO later_credits(kind,item_id,artist_id) SELECT CASE WHEN ?3=0 THEN 'split first' ELSE 'split' END,?1,?2 WHERE EXISTS (SELECT 1 FROM merges)`, id, nid, i); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO later_credits(kind,item_id,artist_id) SELECT c.kind,c.item_id,?2 FROM later_credits c WHERE c.artist_id=?1 AND CASE c.kind
			WHEN 'track' THEN NOT EXISTS (SELECT 1 FROM track_artists WHERE track_id=c.item_id AND artist_id=?2)
			WHEN 'album' THEN NOT EXISTS (SELECT 1 FROM album_artists WHERE album_id=c.item_id AND artist_id=?2)
			WHEN 'owner' THEN NOT EXISTS (SELECT 1 FROM album_artists WHERE album_id=c.item_id AND artist_id=?2) ELSE 0 END`, id, nid); err != nil {
			return nil, err
		}
		// the first part keeps the primary role the combined artist had
		if _, err := tx.Exec(`INSERT INTO track_artists(track_id,artist_id,is_primary) SELECT track_id,?,CASE WHEN ?=0 THEN is_primary ELSE 0 END FROM track_artists WHERE artist_id=? ON CONFLICT(track_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`, nid, i, id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO album_artists(album_id,artist_id,is_primary) SELECT album_id,?,CASE WHEN ?=0 THEN is_primary ELSE 0 END FROM album_artists WHERE artist_id=? ON CONFLICT(album_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`, nid, i, id); err != nil {
			return nil, err
		}
	}
	raw, _ := json.Marshal(clean)
	rows, err := tx.Query(`SELECT key FROM aliases WHERE kind='artist' AND item_id=?`, id)
	if err != nil {
		return nil, err
	}
	keys := []string{Key(old)}
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			keys = append(keys, k)
		}
	}
	rows.Close()
	for _, k := range keys {
		if _, err := tx.Exec(`INSERT INTO artist_splits(key,names) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET names=excluded.names`, k, string(raw)); err != nil {
			return nil, err
		}
	}
	for _, q := range []string{`DELETE FROM aliases WHERE kind='artist' AND item_id=?`, `DELETE FROM links WHERE kind='artist' AND item_id=?`, `DELETE FROM image_tries WHERE kind='artist' AND item_id=?`, `DELETE FROM not_dupes WHERE kind='artist' AND ? IN (a,b)`, `DELETE FROM settings WHERE k='own_picture:artist:'||?`, `DELETE FROM artists WHERE id=?`} {
		if _, err := tx.Exec(q, id); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit()
}
