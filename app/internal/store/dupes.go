package store

import (
	"database/sql"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"playtrail/internal/textnorm"
)

// DupeItem is one member of a group of duplicates. The first item of a group is the one to keep.
type DupeItem struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	Sub   string `json:"sub"`
	Plays int    `json:"plays"`
}

// Dupes are artists, albums and tracks that are probably the same thing written differently.
type Dupes struct {
	Artists [][]DupeItem `json:"artists"`
	Albums  [][]DupeItem `json:"albums"`
	Tracks  [][]DupeItem `json:"tracks"`
	Hidden  int          `json:"hidden"` // groups left out because someone said they are not the same
}

// Credited returns the albums and tracks of these artists.
func (s *Store) Credited(artists []int64) (albums, tracks map[int64]bool, err error) {
	albums, tracks = map[int64]bool{}, map[int64]bool{}
	for _, artist := range artists {
		for q, out := range map[string]map[int64]bool{`SELECT album_id FROM album_artists WHERE artist_id=?`: albums, `SELECT track_id FROM track_artists WHERE artist_id=?`: tracks} {
			rows, err := s.DB.Query(q, artist)
			if err != nil {
				return nil, nil, err
			}
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return nil, nil, err
				}
				out[id] = true
			}
			if err := rows.Err(); err != nil {
				return nil, nil, err
			}
		}
	}
	return albums, tracks, nil
}

// Meets reports whether one of these albums or tracks is the same as one that is not among them.
func (d Dupes) Meets(albums, tracks map[int64]bool) bool {
	mixed := func(groups [][]DupeItem, own map[int64]bool) bool {
		return slices.ContainsFunc(groups, func(g []DupeItem) bool {
			return slices.ContainsFunc(g, func(it DupeItem) bool { return own[it.ID] }) && slices.ContainsFunc(g, func(it DupeItem) bool { return !own[it.ID] })
		})
	}
	return mixed(d.Albums, albums) || mixed(d.Tracks, tracks)
}

// NewSince reports whether two albums or tracks are the same now that were not in one group before.
func (d Dupes) NewSince(before Dupes) bool {
	added := func(now, old [][]DupeItem) bool {
		group := map[int64]int{} // from 1
		for i, g := range old {
			for _, it := range g {
				group[it.ID] = i + 1
			}
		}
		return slices.ContainsFunc(now, func(g []DupeItem) bool {
			return slices.ContainsFunc(g, func(it DupeItem) bool { return group[it.ID] == 0 || group[it.ID] != group[g[0].ID] })
		})
	}
	return added(d.Albums, before.Albums) || added(d.Tracks, before.Tracks)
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
	if d.Artists, err = s.dupeGroups("artist", &d.Hidden, `SELECT a.id, a.name, '', coalesce(a.image,''), coalesce((SELECT sum(ts.plays) FROM track_artists ta
		JOIN track_stats ts ON ts.track_id=ta.track_id WHERE ta.artist_id=a.id),0) FROM artists a`,
		func(name, _ string) string { return artistKey(name) }); err != nil {
		return d, err
	}
	if d.Albums, err = s.dupeGroups("album", &d.Hidden, `SELECT b.id, b.title,
		coalesce((SELECT group_concat(name, ', ') FROM (SELECT ar.name FROM album_artists x JOIN artists ar ON ar.id=x.artist_id WHERE x.album_id=b.id ORDER BY ar.id)),''), coalesce(b.image,''),
		coalesce((SELECT sum(ts.plays) FROM tracks t JOIN track_stats ts ON ts.track_id=t.id WHERE t.album_id=b.id),0)
		FROM albums b WHERE b.various=0`,
		func(title, artists string) string { return artists + "\x00" + dupeKey(title) }); err != nil {
		return d, err
	}
	d.Tracks, err = s.dupeGroups("track", &d.Hidden, `SELECT t.id, t.title, t.album_id||'|'||b.title||' · '||coalesce((SELECT group_concat(name, ', ') FROM
		(SELECT ar.name FROM track_artists x JOIN artists ar ON ar.id=x.artist_id WHERE x.track_id=t.id ORDER BY x.is_primary DESC, ar.id)),''), coalesce(b.image,''),
		coalesce((SELECT plays FROM track_stats WHERE track_id=t.id),0) FROM tracks t JOIN albums b ON b.id=t.album_id`,
		func(title, sub string) string { return sub[:strings.IndexByte(sub, '|')] + "\x00" + trackKey(title) })
	for _, g := range d.Tracks { // the album id was only there to group by
		for i := range g {
			g[i].Sub = g[i].Sub[strings.IndexByte(g[i].Sub, '|')+1:]
		}
	}
	return d, err
}

// dupeGroups runs q (id, name, sub, image, plays) and groups the rows on key; an empty key never groups. What someone
// said is not the same never ends up in one group; hidden counts the groups that are gone because of that.
func (s *Store) dupeGroups(kind string, hidden *int, q string, key func(name, sub string) string) ([][]DupeItem, error) {
	apart, err := notDupes(s.DB, kind)
	if err != nil {
		return nil, err
	}
	alone := apart        // what never goes together, for whatever reason
	if kind == "artist" { // two who made a track together are two artists, also with the same name
		if alone, err = pairs(s.DB.Query(`SELECT DISTINCT x.artist_id,o.artist_id FROM track_artists x JOIN track_artists o ON o.track_id=x.track_id AND o.artist_id>x.artist_id`)); err != nil {
			return nil, err
		}
		maps.Copy(alone, apart)
	}
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := map[string][]DupeItem{}
	for rows.Next() {
		var it DupeItem
		if err := rows.Scan(&it.ID, &it.Name, &it.Sub, &it.Image, &it.Plays); err != nil {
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
		groups := splitApart(g, alone)
		if len(groups) == 0 && len(splitApart(g, apart)) == 0 {
			*hidden++
		}
		out = append(out, groups...)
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

type idPair [2]int64

func pair(a, b int64) idPair { return idPair{min(a, b), max(a, b)} }

func notDupes(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, kind string) (map[idPair]bool, error) {
	return pairs(q.Query(`SELECT a,b FROM not_dupes WHERE kind=?`, kind))
}

func pairs(rows *sql.Rows, err error) (map[idPair]bool, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[idPair]bool{}
	for rows.Next() {
		var p idPair
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

// splitApart divides a group so that no two in it were told apart. What is left alone is no double any more.
func splitApart(g []DupeItem, apart map[idPair]bool) (out [][]DupeItem) {
	if len(apart) == 0 {
		return [][]DupeItem{g}
	}
	var groups [][]DupeItem
next:
	for _, it := range g {
	group:
		for i, have := range groups {
			for _, o := range have {
				if apart[pair(it.ID, o.ID)] {
					continue group
				}
			}
			groups[i] = append(groups[i], it)
			continue next
		}
		groups = append(groups, []DupeItem{it})
	}
	for _, x := range groups {
		if len(x) > 1 {
			out = append(out, x)
		}
	}
	return out
}

// NotDupes remembers that these items are not the same, or with undo forgets it again.
func (s *Store) NotDupes(kind string, ids []int64, undo bool) error {
	if _, ok := mergeTables[kind]; !ok || len(ids) < 2 || len(ids) > 50 {
		return UserError("This is not possible")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT OR IGNORE INTO not_dupes(kind,a,b) VALUES(?,?,?)`
	if undo {
		q = `DELETE FROM not_dupes WHERE kind=? AND a=? AND b=?`
	}
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if a == b {
				continue
			}
			p := pair(a, b)
			if _, err := tx.Exec(q, kind, p[0], p[1]); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ForgetNotDupes suggests everything again.
func (s *Store) ForgetNotDupes() error {
	_, err := s.DB.Exec(`DELETE FROM not_dupes`)
	return err
}
