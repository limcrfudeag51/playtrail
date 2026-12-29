package store

import (
	"database/sql"
	"strings"
	"time"
)

// unplayedFor: how long a track that started playing may stay without a listen. Long enough for a
// scrobble sent at the end of the track; if one comes later still, the track is simply made again.
const unplayedFor = 30 * time.Minute

// AddUnplayed makes the artist, album and track of something that just started playing, so it has a page
// and a cover before the first listen comes in. DropUnplayed takes it away again when that listen never comes.
func (s *Store) AddUnplayed(l Listen) error {
	l.Track = strings.TrimSpace(l.Track)
	l.Artists, l.ArtistMBIDs = cleanArtists(l.Artists, l.ArtistMBIDs)
	if l.Track == "" || len(l.Artists) == 0 {
		return ErrInvalid
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id, err := resolve(tx, l)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO unplayed(track_id,at) VALUES(?,?)`, id, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// DropUnplayed removes tracks from AddUnplayed that were skipped, with their album and artists when nothing else
// uses those. Only rows AddUnplayed made are looked at. dir is where the pictures are.
func (s *Store) DropUnplayed(dir string) (dropped int, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM unplayed WHERE track_id IN (SELECT track_id FROM listens)`); err != nil {
		return 0, err
	}
	now := time.Now()
	ids, err := column[int64](tx.Query(`SELECT track_id FROM unplayed WHERE at<? AND track_id NOT IN
		(SELECT track_id FROM playing WHERE track_id IS NOT NULL AND expires>?)`, now.Add(-unplayedFor).Unix(), now.Unix()))
	if err != nil {
		return 0, err
	}
	var images []string
	for _, id := range ids {
		gone, err := dropTrack(tx, id)
		if err != nil {
			return 0, err
		}
		images = append(images, gone...)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	s.DeleteUnreferencedImage(dir, images...)
	return len(ids), nil
}

// dropTrack removes a track without listens, with its album and artists when nothing else uses those. It returns their pictures.
func dropTrack(tx *sql.Tx, id int64) (images []string, err error) {
	remove := func(kind string, id int64) error {
		table := kind + "s"
		if kind != "track" {
			img, err := column[string](tx.Query(`SELECT image FROM `+table+` WHERE id=? AND image!=''`, id))
			if err != nil {
				return err
			}
			images = append(images, img...)
		}
		// ids are used again, so nothing that belongs to this one may stay behind
		for _, q := range []string{`DELETE FROM aliases WHERE kind=?1 AND item_id=?2`, `DELETE FROM links WHERE kind=?1 AND item_id=?2`, `DELETE FROM image_tries WHERE kind=?1 AND item_id=?2`, `DELETE FROM not_dupes WHERE kind=?1 AND ?2 IN (a,b)`,
			`DELETE FROM later_credits WHERE item_id=?2 AND (kind=?1 OR kind='owner' AND ?1='album' OR kind='empty' AND ?1='track') OR artist_id=?2 AND ?1='artist'`,
			`DELETE FROM settings WHERE ?1='album' AND k IN ('discs:'||?2,'navidrome_cover:'||?2,'jellyfin_cover:'||?2)`, `DELETE FROM settings WHERE k='own_picture:'||?1||':'||?2`, `DELETE FROM ` + table + ` WHERE ?1!='' AND id=?2`} {
			if _, err := tx.Exec(q, kind, id); err != nil {
				return err
			}
		}
		return nil
	}
	albums, err := column[int64](tx.Query(`SELECT album_id FROM tracks WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	artists, err := column[int64](tx.Query(`SELECT artist_id FROM track_artists WHERE track_id=?`, id))
	if err != nil {
		return nil, err
	}
	if err := remove("track", id); err != nil { // also its row in unplayed
		return nil, err
	}
	for _, x := range []struct {
		kind, used string
		ids        []int64
	}{
		{"album", `SELECT count(*) FROM tracks WHERE album_id=?`, albums},
		{"artist", `SELECT (SELECT count(*) FROM track_artists WHERE artist_id=?1)+(SELECT count(*) FROM album_artists WHERE artist_id=?1)`, artists},
	} {
		for _, id := range x.ids {
			var n int
			if err := tx.QueryRow(x.used, id).Scan(&n); err != nil {
				return nil, err
			}
			if n == 0 { // undoing a merge needs what it went into
				if err := tx.QueryRow(`SELECT count(*) FROM merge_items WHERE kind=? AND item_id=?`, x.kind, id).Scan(&n); err != nil {
					return nil, err
				}
			}
			if n == 0 {
				if err := remove(x.kind, id); err != nil {
					return nil, err
				}
			}
		}
	}
	return images, nil
}

// keepUnplayed: someone gave the artist, album or track a picture or name of their own, so DropUnplayed leaves it alone.
func keepUnplayed(q execer, kind string, id int64) error {
	tracks := map[string]string{
		"track":  `SELECT ?`,
		"album":  `SELECT id FROM tracks WHERE album_id=?`,
		"artist": `SELECT track_id FROM track_artists WHERE artist_id=?`,
	}[kind]
	_, err := q.Exec(`DELETE FROM unplayed WHERE track_id IN (`+tracks+`)`, id)
	return err
}

// column reads the rows of a query for one column.
func column[T any](rows *sql.Rows, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var v T
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
