package store

import "time"

// MissingYears lists albums whose release year was never looked up: the most played this year first
// (that is what "Playtrail Rewind" needs), then the most played ever.
// Compilations are left out: their year says little about when their songs came out.
func (s *Store) MissingYears(limit int) ([]Missing, error) {
	jan1 := time.Date(time.Now().Year(), 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	return scanMissing(s.DB.Query(`SELECT b.id, b.title, `+albumArtist+`, COALESCE(b.mbid,'') FROM albums b
		WHERE b.various=0 AND NOT EXISTS (SELECT 1 FROM album_years y WHERE y.album_id=b.id)
		ORDER BY (SELECT count(*) FROM tracks t JOIN listens l ON l.track_id=t.id WHERE t.album_id=b.id AND l.ts>=?) DESC,
		  (SELECT COALESCE(sum(x.plays),0) FROM tracks t JOIN track_stats x ON x.track_id=t.id WHERE t.album_id=b.id) DESC, b.id
		LIMIT ?`, jan1, limit))
}

// SetAlbumYear stores the year an album first came out; 0 means looked up but not found. A deleted album is skipped.
// shortcut: an album settled as 0 is never looked up again, not even after its title is corrected; add a retry (like image_tries) if that turns out to matter.
func (s *Store) SetAlbumYear(id int64, year int) error {
	_, err := s.DB.Exec(`INSERT INTO album_years(album_id,year) SELECT id,? FROM albums WHERE id=?
		ON CONFLICT(album_id) DO UPDATE SET year=excluded.year`, year, id)
	return err
}

// ReleaseYears counts the listens in [from,to) per release year of their album; unknown years are left out.
func (s *Store) ReleaseYears(from, to int64) (map[int]int, error) {
	rows, err := s.DB.Query(`SELECT y.year, count(*) FROM listens l JOIN tracks t ON t.id=l.track_id
		JOIN album_years y ON y.album_id=t.album_id WHERE l.ts>=? AND l.ts<? AND y.year>0 GROUP BY y.year`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var y, n int
		if err := rows.Scan(&y, &n); err != nil {
			return nil, err
		}
		out[y] = n
	}
	return out, rows.Err()
}

// DatedAlbum identifies an endpoint of the listener's known release years.
type DatedAlbum struct {
	ID    int64  `json:"id"`
	Image string `json:"image,omitempty"`
	Title string `json:"title"`
	Year  int    `json:"year"`
}

func (s *Store) AlbumRange(from, to int64, year int) (*DatedAlbum, *DatedAlbum, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT y.year,a.title,a.id,coalesce(a.image,'') FROM listens l
 JOIN tracks t ON t.id=l.track_id JOIN albums a ON a.id=t.album_id
 JOIN album_years y ON y.album_id=a.id
 WHERE l.ts>=? AND l.ts<? AND y.year BETWEEN 1 AND ?
 ORDER BY y.year,a.title,a.id`, from, to, year)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var oldest, newest *DatedAlbum
	for rows.Next() {
		var a DatedAlbum
		if err := rows.Scan(&a.Year, &a.Title, &a.ID, &a.Image); err != nil {
			return nil, nil, err
		}
		if oldest == nil {
			oldest = &a
		}
		newest = &a
	}
	return oldest, newest, rows.Err()
}
