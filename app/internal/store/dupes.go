package store

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"playtrail/internal/textnorm"
)

// DupeItem is one member of a group of duplicates. The first item of a group is the one to keep.
type DupeItem struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Sub   string `json:"sub"`
	Plays int    `json:"plays"`
}

// Dupes are artists, albums and tracks that are probably the same thing written differently.
type Dupes struct {
	Artists [][]DupeItem `json:"artists"`
	Albums  [][]DupeItem `json:"albums"`
	Tracks  [][]DupeItem `json:"tracks"`
}

var (
	remasterTag = regexp.MustCompile(`(?i)\s*[-–(\[]\s*(\d{4}\s+)?remaster(ed)?(\s+\d{4})?(\s+version)?\s*[)\]]?`)
	featTag     = regexp.MustCompile(`(?i)\s*[(\[](feat\.?|ft\.?|featuring|with)\s[^)\]]*[)\]]`)
)

// dupeKey folds case, accents and punctuation away: "Run–D.M.C." and "Run-DMC" meet. Letters of any script count.
func dupeKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, textnorm.Fold(s))
}

func artistKey(name string) string {
	return dupeKey(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "the "))
}

// trackKey also drops remaster labels and featured artists in brackets, but keeps "Radio Edit" or "Club Mix":
// those are different recordings.
func trackKey(title string) string {
	return dupeKey(featTag.ReplaceAllString(remasterTag.ReplaceAllString(title, ""), ""))
}

// FindDuplicates lists what looks double: artists by name, albums by title and artists (no compilations),
// tracks by title on the same album. Most played first, within a group and between groups.
func (s *Store) FindDuplicates() (Dupes, error) {
	var d Dupes
	var err error
	if d.Artists, err = s.dupeGroups(`SELECT a.id, a.name, '', coalesce((SELECT sum(ts.plays) FROM track_artists ta
		JOIN track_stats ts ON ts.track_id=ta.track_id WHERE ta.artist_id=a.id),0) FROM artists a`,
		func(name, _ string) string { return artistKey(name) }); err != nil {
		return d, err
	}
	if d.Albums, err = s.dupeGroups(`SELECT b.id, b.title,
		coalesce((SELECT group_concat(name, ', ') FROM (SELECT ar.name FROM album_artists x JOIN artists ar ON ar.id=x.artist_id WHERE x.album_id=b.id ORDER BY ar.id)),''),
		coalesce((SELECT sum(ts.plays) FROM tracks t JOIN track_stats ts ON ts.track_id=t.id WHERE t.album_id=b.id),0)
		FROM albums b WHERE b.various=0`,
		func(title, artists string) string { return artists + "\x00" + dupeKey(title) }); err != nil {
		return d, err
	}
	d.Tracks, err = s.dupeGroups(`SELECT t.id, t.title, t.album_id||'|'||b.title||' · '||coalesce((SELECT group_concat(name, ', ') FROM
		(SELECT ar.name FROM track_artists x JOIN artists ar ON ar.id=x.artist_id WHERE x.track_id=t.id ORDER BY x.is_primary DESC, ar.id)),''),
		coalesce((SELECT plays FROM track_stats WHERE track_id=t.id),0) FROM tracks t JOIN albums b ON b.id=t.album_id`,
		func(title, sub string) string { return sub[:strings.IndexByte(sub, '|')] + "\x00" + trackKey(title) })
	for _, g := range d.Tracks { // the album id was only there to group by
		for i := range g {
			g[i].Sub = g[i].Sub[strings.IndexByte(g[i].Sub, '|')+1:]
		}
	}
	return d, err
}

// dupeGroups runs q (id, name, sub, plays) and groups the rows on key; an empty key never groups.
func (s *Store) dupeGroups(q string, key func(name, sub string) string) ([][]DupeItem, error) {
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := map[string][]DupeItem{}
	for rows.Next() {
		var it DupeItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Sub, &it.Plays); err != nil {
			return nil, err
		}
		if k := key(it.Name, it.Sub); k != "" && !strings.HasSuffix(k, "\x00") {
			byKey[k] = append(byKey[k], it)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := [][]DupeItem{} // never null in JSON: the page counts them
	for _, g := range byKey {
		if len(g) < 2 {
			continue
		}
		sort.Slice(g, func(i, j int) bool { return g[i].Plays > g[j].Plays || g[i].Plays == g[j].Plays && g[i].ID < g[j].ID })
		out = append(out, g)
	}
	total := func(g []DupeItem) (n int) {
		for _, it := range g {
			n += it.Plays
		}
		return n
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := total(out[i]), total(out[j]); a != b {
			return a > b
		}
		return out[i][0].ID < out[j][0].ID
	})
	return out, nil
}

// MergeTracks moves the listens, credits and spellings of track `from` into `into` (same album) and removes `from`.
func (s *Store) MergeTracks(from, into int64) error {
	if from == into {
		return errors.New("choose another track")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if tx.QueryRow(`SELECT count(DISTINCT album_id) FROM tracks WHERE id IN (?,?) HAVING count(*)=2`, from, into).Scan(&n); n != 1 {
		return errors.New("track not found, or not on the same album")
	}
	if err := mergeTrackInto(tx, from, into); err != nil {
		return err
	}
	if err := rebuildTrackStats(tx, into); err != nil {
		return err
	}
	return tx.Commit()
}
