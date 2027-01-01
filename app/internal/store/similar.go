package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Similar is an artist that resembles another one, by name: it need not be in the library.
type Similar struct {
	Name  string  `json:"n"`
	Score float64 `json:"s"`
}

// WithoutSimilar lists the artists that were not looked up yet under the name they have now, or not since before, most
// played first.
func (s *Store) WithoutSimilar(before int64, limit int) ([]Item, error) {
	return s.items("artist", `SELECT a.id,a.name,NULL,NULL,NULL,sum(l.plays) c,max(l.last_ts) FROM track_stats l
		JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id
		LEFT JOIN artist_similar x ON x.artist_id=a.id
		WHERE x.artist_id IS NULL OR x.name<>a.name OR x.at<? GROUP BY a.id ORDER BY c DESC,a.id LIMIT ?`, before, limit)
}

// SetSimilar stores what was found, also nothing. It does nothing when the artist is gone or has another name by now.
func (s *Store) SetSimilar(id int64, name string, at int64, list []Similar) error {
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT OR REPLACE INTO artist_similar(artist_id,name,at,items) SELECT id,name,?,? FROM artists WHERE id=? AND name=?`, at, string(b), id, name)
	return err
}

// SimilarTo returns the name of an artist, what was found for it and when: 0 when it was not looked up under this name.
func (s *Store) SimilarTo(id int64) (name string, list []Similar, at int64, err error) {
	if err = s.DB.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&name); err != nil {
		return
	}
	var raw string
	err = s.DB.QueryRow(`SELECT items,at FROM artist_similar WHERE artist_id=? AND name=?`, id, name).Scan(&raw, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return name, nil, 0, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &list)
	}
	return
}

// ArtistByName finds an artist in the library, also by another spelling, with its plays; ok is false when it is not there.
func (s *Store) ArtistByName(name string) (it Item, ok bool) {
	var id int64
	if s.DB.QueryRow(`SELECT item_id FROM aliases WHERE kind='artist' AND key=? LIMIT 1`, Key(name)).Scan(&id) != nil {
		return it, false
	}
	return s.ArtistItem(id)
}

// ArtistItem is an artist with its plays.
func (s *Store) ArtistItem(id int64) (it Item, ok bool) {
	var img sql.NullString
	err := s.DB.QueryRow(`SELECT a.id,a.name,a.image,(SELECT coalesce(sum(l.plays),0) FROM track_artists ta JOIN track_stats l ON l.track_id=ta.track_id WHERE ta.artist_id=a.id)
		FROM artists a WHERE a.id=?`, id).Scan(&it.ID, &it.Title, &img, &it.Count)
	it.Image = img.String
	return it, err == nil
}

// StrangerImage returns the picture of an artist that is not in the library; tried says whether one was looked for.
func (s *Store) StrangerImage(name string) (image string, tried bool) {
	err := s.DB.QueryRow(`SELECT image FROM stranger_images WHERE key=?`, Key(name)).Scan(&image)
	return image, err == nil
}

// SetStrangerImage stores the picture of an artist that is not in the library, "" when there is none.
func (s *Store) SetStrangerImage(name, image string) error {
	_, err := s.DB.Exec(`INSERT OR REPLACE INTO stranger_images(key,image) VALUES(?,?)`, Key(name), image)
	return err
}
