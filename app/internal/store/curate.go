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

// MissingFor returns what the picture fetcher needs to look an item up again.
func (s *Store) MissingFor(kind string, id int64) (Missing, error) {
	m := Missing{ID: id}
	var err error
	switch kind {
	case "artist":
		err = s.DB.QueryRow(`SELECT name, coalesce(mbid,'') FROM artists WHERE id=?`, id).Scan(&m.Name, &m.MBID)
	case "album":
		err = s.DB.QueryRow(`SELECT b.title, coalesce((SELECT ar.name FROM album_artists x JOIN artists ar ON ar.id=x.artist_id
			WHERE x.album_id=b.id ORDER BY x.is_primary DESC LIMIT 1),''), coalesce(b.mbid,'') FROM albums b WHERE b.id=?`, id).Scan(&m.Name, &m.Artist, &m.MBID)
	default:
		return m, fmt.Errorf("unknown kind: %s", kind)
	}
	return m, err
}

// MergeArtists moves everything of artist `from` to `into` and removes `from`.
// Later scrobbles with the old name end up at `into` too (the alias moves along).
func (s *Store) MergeArtists(from, into int64) error {
	if from == into {
		return UserError("choose another artist")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM artists WHERE id IN (?,?)`, from, into).Scan(&n); err != nil {
		return err
	}
	if n != 2 {
		return UserError("artist not found")
	}
	for _, q := range []string{
		`INSERT INTO track_artists(track_id,artist_id,is_primary) SELECT track_id,?,is_primary FROM track_artists WHERE artist_id=? ON CONFLICT(track_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`INSERT INTO album_artists(album_id,artist_id,is_primary) SELECT album_id,?,is_primary FROM album_artists WHERE artist_id=? ON CONFLICT(album_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
	} {
		if _, err := tx.Exec(q, into, from); err != nil {
			return err
		}
	}
	for _, q := range []string{
		`UPDATE OR IGNORE aliases SET item_id=?, is_primary=0 WHERE kind='artist' AND item_id=?`,
		`UPDATE OR IGNORE links SET item_id=? WHERE kind='artist' AND item_id=?`,
		`UPDATE artists SET image=(SELECT image FROM artists WHERE id=?2) WHERE id=?1 AND (image IS NULL OR image='')`,
	} {
		if _, err := tx.Exec(q, into, from); err != nil {
			return err
		}
	}
	for _, q := range []string{`DELETE FROM aliases WHERE kind='artist' AND item_id=?`, `DELETE FROM links WHERE kind='artist' AND item_id=?`, `DELETE FROM image_tries WHERE kind='artist' AND item_id=?`, `DELETE FROM artists WHERE id=?`} {
		if _, err := tx.Exec(q, from); err != nil {
			return err
		}
	}
	return tx.Commit()
}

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
		// the first part keeps the primary role the combined artist had
		if _, err := tx.Exec(`INSERT OR IGNORE INTO track_artists(track_id,artist_id,is_primary) SELECT track_id,?,CASE WHEN ?=0 THEN is_primary ELSE 0 END FROM track_artists WHERE artist_id=?`, nid, i, id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) SELECT album_id,?,CASE WHEN ?=0 THEN is_primary ELSE 0 END FROM album_artists WHERE artist_id=?`, nid, i, id); err != nil {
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
	for _, q := range []string{`DELETE FROM aliases WHERE kind='artist' AND item_id=?`, `DELETE FROM links WHERE kind='artist' AND item_id=?`, `DELETE FROM image_tries WHERE kind='artist' AND item_id=?`, `DELETE FROM artists WHERE id=?`} {
		if _, err := tx.Exec(q, id); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit()
}

// MergeAlbums moves everything of album `from` into `into` (same-titled tracks are combined, their
// listens added together) and removes `from`. The old title keeps pointing at `into` for later scrobbles.
func (s *Store) MergeAlbums(from, into int64) error {
	if from == into {
		return UserError("choose another album")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM albums WHERE id IN (?,?)`, from, into).Scan(&n); err != nil {
		return err
	}
	if n != 2 {
		return UserError("album not found")
	}
	target := map[string]int64{}
	rows, err := tx.Query(`SELECT id,title FROM tracks WHERE album_id=?`, into)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var title string
		if rows.Scan(&id, &title) == nil {
			target[Key(title)] = id
		}
	}
	rows.Close()
	type tr struct {
		id    int64
		title string
	}
	var moving []tr
	rows, err = tx.Query(`SELECT id,title FROM tracks WHERE album_id=?`, from)
	if err != nil {
		return err
	}
	for rows.Next() {
		var t tr
		if rows.Scan(&t.id, &t.title) == nil {
			moving = append(moving, t)
		}
	}
	rows.Close()
	touched := []int64{}
	for _, t := range moving {
		dst, same := target[Key(t.title)]
		if !same {
			if _, err := tx.Exec(`UPDATE tracks SET album_id=? WHERE id=?`, into, t.id); err != nil {
				return err
			}
			continue
		}
		if err := mergeTrackInto(tx, t.id, dst); err != nil {
			return err
		}
		touched = append(touched, dst)
	}
	for _, id := range touched {
		if err := rebuildTrackStats(tx, id); err != nil {
			return err
		}
	}
	for _, q := range []string{
		`INSERT INTO album_artists(album_id,artist_id,is_primary) SELECT ?1,artist_id,is_primary FROM album_artists WHERE album_id=?2 ON CONFLICT(album_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`UPDATE OR IGNORE aliases SET item_id=?1, is_primary=0 WHERE kind='album' AND item_id=?2`,
		`UPDATE OR IGNORE links SET item_id=?1 WHERE kind='album' AND item_id=?2`,
		`UPDATE albums SET image=(SELECT image FROM albums WHERE id=?2) WHERE id=?1 AND (image IS NULL OR image='')`,
		`UPDATE albums SET mbid=(SELECT mbid FROM albums WHERE id=?2) WHERE id=?1 AND (mbid IS NULL OR mbid='')`,
		`INSERT INTO album_years(album_id,year) SELECT ?1,year FROM album_years WHERE album_id=?2 AND year>0
		 ON CONFLICT(album_id) DO UPDATE SET year=excluded.year WHERE album_years.year=0`,
	} {
		if _, err := tx.Exec(q, into, from); err != nil {
			return err
		}
	}
	for _, q := range []string{`DELETE FROM aliases WHERE kind='album' AND item_id=?`, `DELETE FROM links WHERE kind='album' AND item_id=?`, `DELETE FROM image_tries WHERE kind='album' AND item_id=?`, `DELETE FROM settings WHERE k='discs:'||?`, `DELETE FROM albums WHERE id=?`} {
		if _, err := tx.Exec(q, from); err != nil {
			return err
		}
	}
	// the target album's disc layout no longer matches the merged tracks: look it up again
	if _, err := tx.Exec(`DELETE FROM settings WHERE k='discs:'||?`, into); err != nil {
		return err
	}
	return tx.Commit()
}

// mergeTrackInto moves listens, credits, spellings and "now playing" of track `from` to `into`, then removes `from`.
// Listens at the very same second already exist on `into` and are dropped. Call rebuildTrackStats(into) afterwards.
func mergeTrackInto(tx *sql.Tx, from, into int64) error {
	for _, q := range []string{
		`UPDATE OR IGNORE listens SET track_id=?1 WHERE track_id=?2`,
		`INSERT INTO track_artists(track_id,artist_id,is_primary) SELECT ?1,artist_id,is_primary FROM track_artists WHERE track_id=?2 ON CONFLICT(track_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`UPDATE OR IGNORE aliases SET item_id=?1, is_primary=0 WHERE kind='track' AND item_id=?2`,
		`UPDATE tracks SET duration=(SELECT duration FROM tracks WHERE id=?2) WHERE id=?1 AND duration=0`,
		`UPDATE playing SET track_id=?1 WHERE track_id=?2`, // "now playing" must not point at a track that is gone
	} {
		if _, err := tx.Exec(q, into, from); err != nil {
			return err
		}
	}
	for _, q := range []string{`DELETE FROM listens WHERE track_id=?`, `DELETE FROM aliases WHERE kind='track' AND item_id=?`, `DELETE FROM track_stats WHERE track_id=?`, `DELETE FROM tracks WHERE id=?`} {
		if _, err := tx.Exec(q, from); err != nil {
			return err
		}
	}
	return nil
}

// rebuildTrackStats recounts a track: moving listens between tracks does not fire the track_stats triggers.
func rebuildTrackStats(tx *sql.Tx, id int64) error {
	if _, err := tx.Exec(`DELETE FROM track_stats WHERE track_id=?`, id); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO track_stats(track_id,plays,first_ts,last_ts) SELECT track_id,count(*),min(ts),max(ts) FROM listens WHERE track_id=? GROUP BY track_id`, id)
	return err
}
