package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var validImageID = regexp.MustCompile(`^[a-f0-9-]{8,64}$`)

// Missing is an artist or album that has no picture yet.
type Missing struct {
	ID     int64
	Name   string // artist name or album title
	Artist string // album only: first artist
	MBID   string
}

// retryAfter is how long we leave an item alone after a failed lookup.
const retryAfter = 7 * 24 * time.Hour

// MissingImages lists items without a picture that were not tried recently.
func (s *Store) MissingImages(kind string, limit int) ([]Missing, error) {
	cutoff := time.Now().Add(-retryAfter).Unix()
	var q string
	switch kind {
	case "artist":
		q = `SELECT a.id, a.name, '', COALESCE(a.mbid,'') FROM artists a
		     WHERE (a.image IS NULL OR a.image='') AND NOT EXISTS (SELECT 1 FROM image_tries t WHERE t.kind='artist' AND t.item_id=a.id AND t.at>?)
		     ORDER BY a.id DESC LIMIT ?`
	case "album":
		q = `SELECT b.id, b.title, ` + albumArtist + `, COALESCE(b.mbid,'') FROM albums b
		     WHERE (b.image IS NULL OR b.image='') AND NOT EXISTS (SELECT 1 FROM image_tries t WHERE t.kind='album' AND t.item_id=b.id AND t.at>?)
		     ORDER BY b.id DESC LIMIT ?`
	default:
		return nil, fmt.Errorf("unknown kind: %s", kind)
	}
	return scanMissing(s.DB.Query(q, cutoff, limit))
}

// albumArtist is the SQL for the first artist of album b.
const albumArtist = `COALESCE((SELECT ar.name FROM album_artists x JOIN artists ar ON ar.id=x.artist_id
	WHERE x.album_id=b.id ORDER BY x.is_primary DESC LIMIT 1),'')`

// scanMissing reads rows of (id, name, artist, mbid).
func scanMissing(rows *sql.Rows, err error) ([]Missing, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Missing
	for rows.Next() {
		var m Missing
		if err := rows.Scan(&m.ID, &m.Name, &m.Artist, &m.MBID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// NavidromeCoverKey is the setting that remembers which Navidrome cover an album got (see server.navidromeCover).
// An album with one is not searched for online again.
func NavidromeCoverKey(albumID int64) string { return fmt.Sprintf("navidrome_cover:%d", albumID) }

// SetImage stores the picture id; MarkTried remembers a failed lookup.
func (s *Store) SetImage(kind string, id int64, image string) error {
	table, err := imageTable(kind)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE `+table+` SET image=? WHERE id=?`, image, id)
	return err
}

// Image returns the stored picture id for an artist or album, or "" when unset.
func (s *Store) Image(kind string, id int64) string {
	table, err := imageTable(kind)
	if err != nil {
		return ""
	}
	var img string
	_ = s.DB.QueryRow(`SELECT coalesce(image,'') FROM `+table+` WHERE id=?`, id).Scan(&img)
	return img
}

// DeleteUnreferencedImage removes cached image files for ids no longer referenced by any artist or album.
func (s *Store) DeleteUnreferencedImage(dir string, ids ...string) {
	if dir == "" {
		return
	}
	for _, img := range ids {
		if !validImageID.MatchString(img) {
			continue
		}
		var refs int
		if s.DB.QueryRow(`SELECT (SELECT count(*) FROM artists WHERE image=?) + (SELECT count(*) FROM albums WHERE image=?)`, img, img).Scan(&refs) == nil && refs == 0 {
			_ = os.RemoveAll(filepath.Join(dir, img[:2], img))
		}
	}
}

func (s *Store) MarkTried(kind string, id int64) error {
	_, err := s.DB.Exec(`INSERT INTO image_tries(kind,item_id,at) VALUES(?,?,?)
		ON CONFLICT(kind,item_id) DO UPDATE SET at=excluded.at`, kind, id, time.Now().Unix())
	return err
}

// ClearTries forgets failed lookups so every missing picture is tried again.
func (s *Store) ClearTries() { s.DB.Exec(`DELETE FROM image_tries`) }

func imageTable(kind string) (string, error) {
	t := map[string]string{"artist": "artists", "album": "albums"}[kind]
	if t == "" {
		return "", fmt.Errorf("unknown kind: %s", kind)
	}
	return t, nil
}

// ImageRefs lists the picture ids that artists or albums point to.
func (s *Store) ImageRefs(kind string) (map[int64]string, error) {
	t, err := imageTable(kind)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,image FROM ` + t + ` WHERE image IS NOT NULL AND image!=''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var img string
		if err := rows.Scan(&id, &img); err != nil {
			return nil, err
		}
		out[id] = img
	}
	return out, rows.Err()
}

// ClearImage forgets a picture reference whose file is gone, so the picture is looked up again at once.
func (s *Store) ClearImage(kind string, id int64) error {
	t, err := imageTable(kind)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(`UPDATE `+t+` SET image=NULL WHERE id=?`, id); err != nil {
		return err
	}
	_, err = s.DB.Exec(`DELETE FROM image_tries WHERE kind=? AND item_id=?`, kind, id)
	return err
}

// MarkTriedSoon remembers a lookup that failed on an error (network, rate limit): try again in an hour, not in a week.
func (s *Store) MarkTriedSoon(kind string, id int64) error {
	_, err := s.DB.Exec(`INSERT INTO image_tries(kind,item_id,at) VALUES(?,?,?)
		ON CONFLICT(kind,item_id) DO UPDATE SET at=excluded.at`, kind, id, time.Now().Add(-retryAfter+time.Hour).Unix())
	return err
}

// CountMissingImages counts albums and artists without a picture.
func (s *Store) CountMissingImages() (albums, artists int) {
	s.DB.QueryRow(`SELECT count(*) FROM albums WHERE image IS NULL OR image=''`).Scan(&albums)
	s.DB.QueryRow(`SELECT count(*) FROM artists WHERE image IS NULL OR image=''`).Scan(&artists)
	return
}

// SuspectAlbums lists albums with a picture whose title equals one of their own track titles: that is how
// albums made up from a single track look, and an old title-only search may have given them another artist's cover.
func (s *Store) SuspectAlbums() ([]int64, error) {
	rows, err := s.DB.Query(`SELECT b.id FROM albums b WHERE b.image IS NOT NULL AND b.image!=''
		AND EXISTS (SELECT 1 FROM tracks t WHERE t.album_id=b.id AND t.title COLLATE LGFOLD = b.title) ORDER BY b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}
