package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"playtrail/internal/textnorm"
)

// MergeSuggestion is something that may be the same as what someone wants to merge, and why.
type MergeSuggestion struct {
	ID    int64  `json:"id"`
	Name  string `json:"title"`
	Image string `json:"image,omitempty"`
	Sub   string `json:"sub"`
	Plays int    `json:"count"`
	Why   string `json:"why"`            // name: the same name; tracks: the same tracks; similar: almost the same name
	Same  int    `json:"same,omitempty"` // how many tracks both have
}

const maxSuggestions = 5

var (
	// another edition of the same album. Not "live", "remixes" or "Taylor's Version": those are other recordings.
	editionTag = regexp.MustCompile(`(?i)\s*(?:[(\[][^)\]]*\b(?:deluxe|expanded|edition|remaster(?:ed)?|anniversary|bonus|reissue|explicit)\b[^)\]]*[)\]]|\s[-–:]\s[^-–:]*\b(?:deluxe|expanded|edition|remaster(?:ed)?|anniversary|reissue)\b.*$)`)
	// the band behind a name: "Bob Marley & The Wailers", "Tyler, The Creator"
	withBand = regexp.MustCompile(`(?i)^\s*(?:,|&|\+|and\b)?\s*(?:the|his|her)\s+\S`)
	numeral  = regexp.MustCompile(`^(?:\d+|[ivx]+)$`)
)

func albumKey(title string) string {
	if k := dupeKey(editionTag.ReplaceAllString(title, "")); k != "" {
		return k
	}
	return dupeKey(title)
}

// numerals are the numbers in a name, so "Vol. 1" is never taken for a typo of "Vol. 2", nor "II" for "III".
func numerals(s string) (out []string) {
	for _, w := range strings.FieldsFunc(textnorm.Fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if numeral.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}

// nearly tells whether two keys differ by a typo: one letter, or two in a longer name. Short names never do.
func nearly(a, b string) bool {
	x, y := []rune(a), []rune(b)
	short, most := min(len(x), len(y)), 1
	if short >= 10 {
		most = 2
	}
	if short < 5 || max(len(x), len(y))-short > most {
		return false
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		diag := row[0]
		row[0] = i + 1
		for j := range y {
			cost := diag
			if x[i] != y[j] {
				cost++
			}
			diag = row[j+1]
			row[j+1] = min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(y)] <= most
}

// bandOf tells whether one name is the other with a band behind it.
func bandOf(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	a, b = textnorm.Fold(strings.TrimSpace(a)), textnorm.Fold(strings.TrimSpace(b))
	return utf8.RuneCountInString(a) >= 4 && strings.HasPrefix(b, a) && withBand.MatchString(b[len(a):])
}

func similar(a, b, keyA, keyB string) bool {
	return nearly(keyA, keyB) && slices.Equal(numerals(a), numerals(b))
}

type named struct {
	id   int64
	name string
}

func names(rows *sql.Rows, err error) ([]named, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []named
	for rows.Next() {
		var n named
		if err := rows.Scan(&n.id, &n.name); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MergeSuggestions finds what may be the same artist or album as id, the most likely first. What someone said is not the
// same is left out.
func (s *Store) MergeSuggestions(kind string, id int64) ([]MergeSuggestion, error) {
	k, ok := mergeTables[kind]
	if !ok || kind == "track" {
		return nil, UserError("This is not possible")
	}
	apart, err := notDupes(s.DB, kind)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var name string
	if err := tx.QueryRow(`SELECT `+k.name+` FROM `+k.table+` WHERE id=?`, id).Scan(&name); errors.Is(err, sql.ErrNoRows) {
		return nil, UserError(k.missing)
	} else if err != nil {
		return nil, err
	}
	find := suggestArtists
	if kind == "album" {
		find = suggestAlbums
	}
	found, err := find(tx, id, name)
	if err != nil {
		return nil, err
	}
	out := []MergeSuggestion{}
	for _, m := range found {
		if m.ID == id || apart[pair(id, m.ID)] {
			continue
		}
		if m.Plays, m.Sub, err = mergeFacts(tx, kind, m.ID); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(`SELECT `+k.name+`,coalesce(image,'') FROM `+k.table+` WHERE id=?`, m.ID).Scan(&m.Name, &m.Image); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	rank := map[string]int{"name": 0, "tracks": 1, "similar": 2}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if rank[a.Why] != rank[b.Why] {
			return rank[a.Why] < rank[b.Why]
		}
		if a.Same != b.Same {
			return a.Same > b.Same
		}
		if a.Plays != b.Plays {
			return a.Plays > b.Plays
		}
		return a.ID < b.ID
	})
	return out[:min(len(out), maxSuggestions)], nil
}

// suggestAlbums looks at the other albums of the same artists: the same title apart from the edition, half of the tracks
// or more in common, or a typo. An album of someone else only counts with the same title and tracks.
func suggestAlbums(tx *sql.Tx, id int64, title string) ([]MergeSuggestion, error) {
	all, err := names(tx.Query(`SELECT id,title FROM albums WHERE id!=?`, id))
	if err != nil {
		return nil, err
	}
	near, err := column[int64](tx.Query(`SELECT DISTINCT o.album_id FROM album_artists x JOIN album_artists o ON o.artist_id=x.artist_id WHERE x.album_id=?1 AND o.album_id!=?1`, id))
	if err != nil {
		return nil, err
	}
	related := map[int64]bool{}
	for _, n := range near {
		related[n] = true
	}
	tracks := func(album int64) (map[string]bool, error) {
		titles, err := column[string](tx.Query(`SELECT title FROM tracks WHERE album_id=?`, album))
		out := map[string]bool{}
		for _, t := range titles {
			if key := trackKey(t); key != "" {
				out[key] = true
			}
		}
		return out, err
	}
	mine, err := tracks(id)
	if err != nil {
		return nil, err
	}
	key := albumKey(title)
	var out []MergeSuggestion
	for _, b := range all {
		other := albumKey(b.name)
		sameName := key != "" && key == other
		if !related[b.id] && !sameName {
			continue
		}
		theirs, err := tracks(b.id)
		if err != nil {
			return nil, err
		}
		m := MergeSuggestion{ID: b.id}
		for t := range theirs {
			if mine[t] {
				m.Same++
			}
		}
		switch {
		case sameName && (related[b.id] || m.Same > 0):
			m.Why = "name"
		case m.Same > 0 && 2*m.Same >= min(len(mine), len(theirs)):
			m.Why = "tracks"
		case related[b.id] && similar(title, b.name, key, other):
			m.Why = "similar"
		default:
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// suggestArtists compares the names, and finds who has the same tracks on an album with the same title. Two artists who
// made a track together are two artists, whatever else they share.
func suggestArtists(tx *sql.Tx, id int64, name string) ([]MergeSuggestion, error) {
	all, err := names(tx.Query(`SELECT id,name FROM artists WHERE id!=?`, id))
	if err != nil {
		return nil, err
	}
	partners, err := column[int64](tx.Query(`SELECT DISTINCT o.artist_id FROM track_artists x JOIN track_artists o ON o.track_id=x.track_id WHERE x.artist_id=?1 AND o.artist_id!=?1`, id))
	if err != nil {
		return nil, err
	}
	same, err := sameTracks(tx, id)
	if err != nil {
		return nil, err
	}
	key := artistKey(name)
	var out []MergeSuggestion
	for _, a := range all {
		if slices.Contains(partners, a.id) {
			continue
		}
		m, other := MergeSuggestion{ID: a.id, Same: same[a.id]}, artistKey(a.name)
		switch {
		case key != "" && key == other:
			m.Why = "name"
		case m.Same > 0:
			m.Why = "tracks"
		case similar(name, a.name, key, other) || bandOf(name, a.name):
			m.Why = "similar"
		default:
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// sameTracks counts per other artist the tracks that this artist has as well, on another album with the same title.
func sameTracks(tx *sql.Tx, id int64) (map[int64]int, error) {
	mine, err := names(tx.Query(`SELECT DISTINCT b.id,b.title FROM track_artists x JOIN tracks t ON t.id=x.track_id JOIN albums b ON b.id=t.album_id WHERE x.artist_id=? AND b.various=0`, id))
	if err != nil {
		return nil, err
	}
	titles, own := map[string][]int64{}, map[int64]bool{}
	for _, b := range mine {
		own[b.id] = true
		if key := albumKey(b.name); key != "" {
			titles[key] = append(titles[key], b.id)
		}
	}
	all, err := names(tx.Query(`SELECT id,title FROM albums WHERE various=0`))
	if err != nil {
		return nil, err
	}
	out := map[int64]int{}
	for _, b := range all {
		with := titles[albumKey(b.name)]
		if own[b.id] || len(with) == 0 {
			continue
		}
		have := map[string]bool{}
		for _, album := range with {
			ts, err := column[string](tx.Query(`SELECT t.title FROM tracks t JOIN track_artists x ON x.track_id=t.id WHERE t.album_id=? AND x.artist_id=?`, album, id))
			if err != nil {
				return nil, err
			}
			for _, t := range ts {
				have[trackKey(t)] = true
			}
		}
		delete(have, "")
		theirs, err := names(tx.Query(`SELECT x.artist_id,t.title FROM tracks t JOIN track_artists x ON x.track_id=t.id WHERE t.album_id=?`, b.id))
		if err != nil {
			return nil, err
		}
		for _, t := range theirs {
			if have[trackKey(t.name)] {
				out[t.id]++
			}
		}
	}
	return out, nil
}
