package store

import (
	"database/sql"
	"strings"
	"unicode"
)

// Genre is a genre with how often it was played. Key is what it goes by in the address: "Post-Rock", "post rock" and
// "postrock" are one genre.
type Genre struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Artists int    `json:"artists,omitempty"`
	Count   int    `json:"count,omitempty"`
	Weight  int    `json:"-"`
	Image   string `json:"image,omitempty"` // of its most played artist
}

// GenreKey leaves the letters and digits of a genre.
func GenreKey(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// ownGenres as the time of the last lookup: the genres are the user's own, so no lookup replaces them.
const ownGenres = 1 << 62

// WithoutGenres lists the artists whose genres were not looked up yet under the name they have now, or not since
// before, most played first.
func (s *Store) WithoutGenres(before int64, limit int) ([]Item, error) {
	return s.items("artist", `SELECT a.id,a.name,NULL,NULL,NULL,sum(l.plays) c,max(l.last_ts) FROM track_stats l
		JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id
		LEFT JOIN genre_tries g ON g.artist_id=a.id
		WHERE g.artist_id IS NULL OR g.at<? OR (g.name<>a.name AND g.at<?) GROUP BY a.id ORDER BY c DESC,a.id LIMIT ?`, before, int64(ownGenres), limit)
}

// ForgetNoGenres makes that artists nothing was found for are looked up again. An empty choice of the user's own stays.
func (s *Store) ForgetNoGenres() error {
	_, err := s.DB.Exec(`DELETE FROM genre_tries WHERE at<? AND artist_id NOT IN (SELECT artist_id FROM artist_genres)`, int64(ownGenres))
	return err
}

// ArtistClues returns what tells an artist from another with the same name: the MusicBrainz id if an app sent it, and
// their most played songs.
func (s *Store) ArtistClues(id int64, songs int) (mbid string, titles []string, err error) {
	if err := s.DB.QueryRow(`SELECT coalesce(mbid,'') FROM artists WHERE id=?`, id).Scan(&mbid); err != nil {
		return "", nil, err
	}
	rows, err := s.DB.Query(`SELECT t.title FROM track_artists ta JOIN tracks t ON t.id=ta.track_id JOIN track_stats l ON l.track_id=t.id
		WHERE ta.artist_id=? GROUP BY t.title ORDER BY sum(l.plays) DESC,t.title LIMIT ?`, id, songs)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return "", nil, err
		}
		titles = append(titles, t)
	}
	return mbid, titles, rows.Err()
}

// SetGenres stores what was found for an artist. It does nothing when the artist is gone, has another name by now or
// genres of the user's own.
func (s *Store) SetGenres(id int64, name string, at int64, genres []Genre) error {
	if s.OwnGenres(id) {
		return nil
	}
	return s.putGenres(id, name, at, genres)
}

// OwnGenres says whether the user chose the genres of this artist.
func (s *Store) OwnGenres(id int64) (own bool) {
	s.DB.QueryRow(`SELECT at=? FROM genre_tries WHERE artist_id=?`, int64(ownGenres), id).Scan(&own)
	return own
}

// SetOwnGenres stores the genres the user chose, in their order; nil goes back to those that are looked up.
func (s *Store) SetOwnGenres(id int64, genres []Genre) error {
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&name); err != nil {
		return err
	}
	at := int64(ownGenres)
	if genres == nil {
		at = 0
	}
	return s.putGenres(id, name, at, genres)
}

func (s *Store) putGenres(id int64, name string, at int64, genres []Genre) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT OR REPLACE INTO genre_tries(artist_id,name,at) SELECT id,name,? FROM artists WHERE id=? AND name=?`, at, id, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM artist_genres WHERE artist_id=?`, id); err != nil {
		return err
	}
	for _, g := range genres {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO artist_genres(artist_id,key,name,weight) VALUES(?,?,?,?)`, id, g.Key, g.Name, g.Weight); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// playsSince counts the plays per track: all of them are kept as totals already.
func playsSince(since int64) (string, []any) {
	if since <= 0 {
		return `SELECT track_id,plays FROM track_stats`, nil
	}
	return `SELECT track_id,count(*) plays FROM listens WHERE ts>=? GROUP BY track_id`, []any{since}
}

// Genres lists the genres played since a time, most played first. A track of two artists counts once per genre.
func (s *Store) Genres(since int64, limit int) ([]Genre, error) {
	plays, args := playsSince(since)
	rows, err := s.DB.Query(`WITH p AS (`+plays+`),
		tg AS (SELECT DISTINCT ta.track_id,g.key FROM artist_genres g JOIN track_artists ta ON ta.artist_id=g.artist_id)
		SELECT tg.key,(SELECT min(name) FROM artist_genres n WHERE n.key=tg.key),sum(p.plays) c
		FROM p JOIN tg ON tg.track_id=p.track_id GROUP BY tg.key ORDER BY c DESC,tg.key LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, at := []Genre{}, map[string]int{}
	for rows.Next() {
		var g Genre
		if err := rows.Scan(&g.Key, &g.Name, &g.Count); err != nil {
			return nil, err
		}
		at[g.Key] = len(out)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	who, err := s.DB.Query(`WITH p AS (`+plays+`), ap AS (SELECT ta.artist_id,sum(p.plays) c FROM p JOIN track_artists ta ON ta.track_id=p.track_id GROUP BY ta.artist_id)
		SELECT g.key,a.image FROM ap JOIN artist_genres g ON g.artist_id=ap.artist_id JOIN artists a ON a.id=ap.artist_id ORDER BY ap.c DESC,a.id`, args...)
	if err != nil {
		return nil, err
	}
	defer who.Close()
	for who.Next() {
		var key string
		var img sql.NullString
		if err := who.Scan(&key, &img); err != nil {
			return nil, err
		}
		if i, ok := at[key]; ok {
			out[i].Artists++
			if out[i].Image == "" {
				out[i].Image = img.String
			}
		}
	}
	return out, who.Err()
}

// ArtistGenres lists the genres of one artist, the best fitting first.
func (s *Store) ArtistGenres(id int64) ([]Genre, error) {
	rows, err := s.DB.Query(`SELECT g.key,(SELECT min(name) FROM artist_genres n WHERE n.key=g.key) FROM artist_genres g WHERE g.artist_id=? ORDER BY g.weight DESC,g.key`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Genre{}
	for rows.Next() {
		var g Genre
		if err := rows.Scan(&g.Key, &g.Name); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GenreView is the page of one genre.
type GenreView struct {
	Genre
	Seconds   int64  `json:"seconds"`
	TopArtist []Item `json:"topArtists"`
	TopAlbum  []Item `json:"topAlbums"`
	TopTrack  []Item `json:"topTracks"`
}

// GetGenre returns sql.ErrNoRows for a genre no artist has.
func (s *Store) GetGenre(key string, since int64) (*GenreView, error) {
	g := &GenreView{Genre: Genre{Key: key}}
	var name sql.NullString
	if err := s.DB.QueryRow(`SELECT min(name) FROM artist_genres WHERE key=?`, key).Scan(&name); err != nil {
		return nil, err
	}
	if !name.Valid {
		return nil, sql.ErrNoRows
	}
	g.Name = name.String
	const theirs = `(SELECT artist_id FROM artist_genres WHERE key=?)`
	const tracks = `l.track_id IN (SELECT track_id FROM track_artists WHERE artist_id IN ` + theirs + `)`
	if err := s.DB.QueryRow(`SELECT count(*),coalesce(sum(coalesce(l.duration,t.duration,0)),0) FROM listens l JOIN tracks t ON t.id=l.track_id
		WHERE l.ts>=? AND `+tracks, since, key).Scan(&g.Count, &g.Seconds); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRow(`SELECT count(DISTINCT ta.artist_id) FROM listens l JOIN track_artists ta ON ta.track_id=l.track_id
		WHERE l.ts>=? AND ta.artist_id IN `+theirs, since, key).Scan(&g.Artists); err != nil {
		return nil, err
	}
	var err error
	if g.TopArtist, err = s.topOf("artist", since, 1<<62, 24, `ta.artist_id IN `+theirs, key); err != nil {
		return nil, err
	}
	if g.TopAlbum, err = s.topOf("album", since, 1<<62, 24, tracks, key); err != nil {
		return nil, err
	}
	g.TopTrack, err = s.topOf("track", since, 1<<62, 10, tracks, key)
	return g, err
}
