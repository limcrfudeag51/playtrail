package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Bio is what is written about an artist, in one language.
type Bio struct {
	Text string `json:"text,omitempty"`
	URL  string `json:"url,omitempty"` // where it is from
	Own  bool   `json:"own,omitempty"` // written by the user
	At   int64  `json:"-"`             // looked up; 0 when not yet, or under another name
	Name string `json:"-"`             // of the artist
}

// ownBio in place of a language: written by the user, for every language and whatever the artist is called.
const ownBio = ""

// ArtistBio returns the stored bio of an artist, and sql.ErrNoRows when there is no such artist.
func (s *Store) ArtistBio(id int64, lang string) (b Bio, err error) {
	if err = s.DB.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&b.Name); err != nil {
		return b, err
	}
	err = s.DB.QueryRow(`SELECT text,url,at,lang=?1 FROM artist_bios WHERE artist_id=?2 AND (lang=?1 OR (lang=?3 AND name=?4))
		ORDER BY lang=?1 DESC LIMIT 1`, ownBio, id, lang, b.Name).Scan(&b.Text, &b.URL, &b.At, &b.Own)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if !strings.HasPrefix(b.URL, "https://") { // a restored back-up can hold anything
		b.URL = ""
	}
	return b, err
}

// SetArtistBio stores a bio, also an empty one. It does nothing when the artist is gone or has another name by now.
func (s *Store) SetArtistBio(id int64, lang string, b Bio) error {
	_, err := s.DB.Exec(`INSERT OR REPLACE INTO artist_bios(artist_id,lang,name,text,url,at) SELECT id,?,name,?,?,? FROM artists WHERE id=? AND name=?`,
		lang, b.Text, b.URL, b.At, id, b.Name)
	return err
}

// SetOwnBio stores the bio the user wrote; without a text it goes back to the one that is looked up.
func (s *Store) SetOwnBio(id int64, b Bio) error {
	if b.Text == "" {
		_, err := s.DB.Exec(`DELETE FROM artist_bios WHERE artist_id=? AND lang=?`, id, ownBio)
		return err
	}
	return s.SetArtistBio(id, ownBio, b)
}

// FoundBios lists the bios of an artist that were looked up.
func (s *Store) FoundBios(id int64) ([]Bio, error) {
	rows, err := s.DB.Query(`SELECT text,url FROM artist_bios WHERE artist_id=? AND lang<>? AND text<>''`, id, ownBio)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bio
	for rows.Next() {
		var b Bio
		if err := rows.Scan(&b.Text, &b.URL); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
