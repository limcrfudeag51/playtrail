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
	Image  string // the picture it has now, when a better one is looked for
	Loose  bool   // album only: a song that was played without an album, so Name is the title of that song
}

// retryAfter is how long we leave an item alone after a failed lookup.
const retryAfter = 7 * 24 * time.Hour

// MissingImages lists items without a picture that were not tried recently: the ones never tried first (newest first),
// then the retries, longest waiting first. That way items that keep failing do not hold up the rest. With `only`, just those ids.
func (s *Store) MissingImages(kind string, limit int, only ...int64) ([]Missing, error) {
	cutoff := time.Now().Add(-retryAfter).Unix()
	from, err := missingFrom(kind)
	if err != nil {
		return nil, err
	}
	among := ""
	if len(only) > 0 {
		among = ` AND x.id IN (` + idList(only) + `)`
	}
	return scanMissing(s.DB.Query(from+` LEFT JOIN image_tries t ON t.kind=? AND t.item_id=x.id
		WHERE (x.image IS NULL OR x.image='') AND (t.at IS NULL OR t.at<=?) AND coalesce(`+ownPicture(kind)+`,'')!='none'`+among+`
		ORDER BY t.at NULLS FIRST, x.id DESC LIMIT ?`, kind, cutoff, limit))
}

// MissingFor returns what the picture fetcher needs to look an item up again.
func (s *Store) MissingFor(kind string, id int64) (Missing, error) {
	from, err := missingFrom(kind)
	if err != nil {
		return Missing{ID: id}, err
	}
	m, err := scanMissing(s.DB.Query(from+` WHERE x.id=?`, id))
	if err == nil && len(m) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return Missing{ID: id}, err
	}
	return m[0], nil
}

// missingFrom starts a query for scanMissing; the item itself is x.
func missingFrom(kind string) (string, error) {
	switch kind {
	case "artist":
		return `SELECT x.id, x.name, '', COALESCE(x.mbid,''), 0 FROM artists x`, nil
	case "album":
		return `SELECT x.id, x.title, ` + albumArtist + `, COALESCE(x.mbid,''),
			COALESCE((SELECT count(*)=1 AND max(t.title COLLATE LGFOLD = x.title) FROM tracks t WHERE t.album_id=x.id),0) FROM albums x`, nil
	}
	return "", fmt.Errorf("unknown kind: %s", kind)
}

// albumArtist is the SQL for the first artist of album x.
const albumArtist = `COALESCE((SELECT ar.name FROM album_artists aa JOIN artists ar ON ar.id=aa.artist_id
	WHERE aa.album_id=x.id ORDER BY aa.is_primary DESC LIMIT 1),'')`

// albumArtistID is the id of that same artist.
const albumArtistID = `COALESCE((SELECT ar.id FROM album_artists aa JOIN artists ar ON ar.id=aa.artist_id
	WHERE aa.album_id=x.id ORDER BY aa.is_primary DESC LIMIT 1),0)`

func scanMissing(rows *sql.Rows, err error) ([]Missing, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Missing
	for rows.Next() {
		var m Missing
		if err := rows.Scan(&m.ID, &m.Name, &m.Artist, &m.MBID, &m.Loose); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// NavidromeCoverKey is the setting that remembers which Navidrome cover an album got (see server.navidromeCover).
// An album with one is not searched for online again.
func NavidromeCoverKey(albumID int64) string { return fmt.Sprintf("navidrome_cover:%d", albumID) }

// SetFoundImage stores a picture that was looked up for m. A lookup takes a while, so it only counts when the item
// still has the picture it had then and is still the same item (ids are used again), and nobody chose its picture. set=false: nothing was changed.
func (s *Store) SetFoundImage(kind string, m Missing, image string) (set bool, err error) {
	q := `UPDATE artists AS x SET image=? WHERE x.id=? AND coalesce(x.image,'')=? AND x.name=? AND ?=''`
	if kind == "album" {
		q = `UPDATE albums AS x SET image=? WHERE x.id=? AND coalesce(x.image,'')=? AND x.title=? AND ` + albumArtist + `=?`
	}
	q += ` AND CASE coalesce(` + ownPicture(kind) + `,'') WHEN 'none' THEN 0 WHEN 'chosen' THEN coalesce(x.image,'')='' ELSE 1 END`
	r, err := s.DB.Exec(q, image, m.ID, m.Image, m.Name, m.Artist)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

// SetImage stores a picture someone chose.
func (s *Store) SetImage(kind string, id int64, image string) error {
	table, err := imageTable(kind)
	if err != nil {
		return err
	}
	return setImage(s.DB, table, kind, id, image)
}

func setImage(q execer, table, kind string, id int64, image string) error {
	r, err := q.Exec(`UPDATE `+table+` SET image=? WHERE id=?`, image, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 { // merged into another one or removed meanwhile
		return ErrItemGone
	}
	return keepUnplayed(q, kind, id)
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

// HoldImages keeps every picture file where it is until the function it returns is called: a backup is being written.
func (s *Store) HoldImages(dir string) func() {
	s.holdMu.Lock()
	defer s.holdMu.Unlock()
	s.holds++
	return func() {
		s.holdMu.Lock()
		s.holds--
		var ids []string
		if s.holds == 0 {
			ids, s.held = s.held, nil
		}
		s.holdMu.Unlock()
		s.DeleteUnreferencedImage(dir, ids...)
	}
}

// DeleteUnreferencedImage removes cached image files for ids no longer referenced by any artist or album, nor by a merge or a choice
// that can be undone.
func (s *Store) DeleteUnreferencedImage(dir string, ids ...string) {
	if dir == "" {
		return
	}
	s.holdMu.Lock()
	defer s.holdMu.Unlock()
	if s.holds > 0 {
		s.held = append(s.held, ids...)
		return
	}
	for _, img := range ids {
		if !validImageID.MatchString(img) {
			continue
		}
		var refs int
		if s.DB.QueryRow(`SELECT (SELECT count(*) FROM artists WHERE image=?) + (SELECT count(*) FROM albums WHERE image=?) + (SELECT count(*) FROM settings WHERE k='avatar' AND v=?)
			+ (SELECT count(*) FROM merges WHERE from_image=? OR into_image=?)
			+ (SELECT count(*) FROM settings WHERE k=? OR k>? AND k<?)`, img, img, img, img, img, oldPicture+img, oldPicture+img+":", oldPicture+img+";").Scan(&refs) == nil && refs == 0 {
			_ = os.RemoveAll(filepath.Join(dir, img[:2], img))
		}
	}
}

// MarkTried leaves an item without a picture alone until next; the zero time means that nobody has it, so for a week.
func (s *Store) MarkTried(kind string, id int64, next time.Time) error {
	if next.IsZero() {
		next = time.Now().Add(retryAfter)
	}
	_, err := s.DB.Exec(`INSERT INTO image_tries(kind,item_id,at) VALUES(?,?,?)
		ON CONFLICT(kind,item_id) DO UPDATE SET at=excluded.at`, kind, id, next.Add(-retryAfter).Unix())
	return err
}

// ClearTries forgets failed lookups so every missing picture is tried again.
func (s *Store) ClearTries() { s.DB.Exec(`DELETE FROM image_tries`) }

// ForgetMisses lets everything that was not found before be looked up again: a source was switched on that was not asked then.
func (s *Store) ForgetMisses() error {
	if _, err := s.DB.Exec(`DELETE FROM image_tries`); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM album_years WHERE year=0`)
	return err
}

func imageTable(kind string) (string, error) {
	t := map[string]string{"artist": "artists", "album": "albums"}[kind]
	if t == "" {
		return "", fmt.Errorf("unknown kind: %s", kind)
	}
	return t, nil
}

// WallCovers is a random pick of album pictures, for the covers behind the login screen.
func (s *Store) WallCovers(n int) ([]string, error) {
	rows, err := s.DB.Query(`SELECT image FROM albums WHERE image IS NOT NULL AND image!='' ORDER BY random() LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var img string
		if err := rows.Scan(&img); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, rows.Err()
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

// CountMissingImages counts albums and artists without a picture, except those that are meant to have none.
func (s *Store) CountMissingImages() (albums, artists int) {
	s.DB.QueryRow(`SELECT count(*) FROM albums x WHERE (image IS NULL OR image='') AND coalesce(` + ownPicture("album") + `,'')!='none'`).Scan(&albums)
	s.DB.QueryRow(`SELECT count(*) FROM artists x WHERE (image IS NULL OR image='') AND coalesce(` + ownPicture("artist") + `,'')!='none'`).Scan(&artists)
	return
}

// AnyArtist reports whether there is anything in the library.
func (s *Store) AnyArtist() (any bool) {
	s.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM artists)`).Scan(&any)
	return any
}

// SuspectAlbums lists albums with a picture whose title equals one of their own track titles: that is how
// albums made up from a single track look, and an old title-only search may have given them another artist's cover.
func (s *Store) SuspectAlbums() ([]int64, error) {
	rows, err := s.DB.Query(`SELECT x.id FROM albums x WHERE x.image IS NOT NULL AND x.image!='' AND coalesce(` + ownPicture("album") + `,'kept')='kept'
		AND EXISTS (SELECT 1 FROM tracks t WHERE t.album_id=x.id AND t.title COLLATE LGFOLD = x.title) ORDER BY x.id`)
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
