package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"playtrail/internal/textnorm"
)

// splitCredit works out which artists a listen belongs to. A name like "A, B" can be two artists or one
// ("Tyler, The Creator"), so it is only taken apart when something says so: a rule the user made, as many
// MusicBrainz ids as names, or a library that already knows the artists apart. Otherwise it stays whole.
// whole is the artist that "A, B" was stored as earlier, or 0.
func splitCredit(q execer, l Listen) (names, mbids []string, whole int64) {
	names, mbids = l.Artists, l.ArtistMBIDs
	if len(mbids) > len(names) && !l.Exact {
		if n, ok := splitByIDs(q, names, mbids); ok {
			for _, name := range names {
				if id, ok := findAlias(q, "artist", name); ok && whole == 0 {
					whole = id
				}
			}
			mbids = slices.Clone(mbids)
			for i, name := range n {
				if id, ok := artistByMBID(q, mbids[i]); ok && isCreditWith(q, id, name) {
					mbids[i] = "" // stored earlier on "A, B" as a whole
				}
			}
			return n, mbids, whole
		}
	}
	if len(mbids) > len(names) {
		mbids = nil // unclear which id belongs to which name; the first one would claim the whole credit
	}
	exact := l.Exact || (len(names) == 1 && len(mbids) == 1 && mbids[0] != "") // one id: one artist
	var outN, outM []string
	for i, n := range names {
		parts := splitRule(q, n)
		if parts == nil && !exact {
			var id int64
			if parts, id = splitByLibrary(q, n); parts != nil && whole == 0 {
				whole = id
			}
		}
		if parts != nil {
			outN, outM = append(outN, parts...), append(outM, make([]string, len(parts))...)
			continue
		}
		m := ""
		if i < len(mbids) {
			m = mbids[i]
		}
		outN, outM = append(outN, n), append(outM, m)
	}
	return outN, outM, whole
}

// splitRule returns the parts of an artist name the user split earlier, or only that name when the user said that it is one artist.
func splitRule(q execer, name string) (parts []string) {
	var raw string
	if q.QueryRow(`SELECT names FROM artist_splits WHERE key=?`, Key(name)).Scan(&raw) != nil || json.Unmarshal([]byte(raw), &parts) != nil || len(parts) == 0 {
		return nil
	}
	return parts
}

// splitByIDs takes the credit apart when that gives exactly one name per MusicBrainz id.
func splitByIDs(q execer, names, mbids []string) ([]string, bool) {
	seen := map[string]bool{"": true}
	for _, m := range mbids {
		if seen[m] {
			return nil, false
		}
		seen[m] = true
	}
	var out []string
	for _, n := range names {
		if splitRule(q, n) != nil || chosenName(q, n) {
			return nil, false
		}
		out = append(out, textnorm.CreditParts(n)...)
	}
	return out, len(out) == len(mbids)
}

// splitByLibrary takes "A, B" apart when A and B are already credited together on a track, or when both were
// played on their own and "A, B" is new. "A & B", "A, The B" and "A, B & C" are left alone: too often that is one act.
func splitByLibrary(q execer, name string) (parts []string, whole int64) {
	parts = strings.Split(name, ", ")
	if len(parts) < 2 || len(parts) > 8 || chosenName(q, name) {
		return nil, 0
	}
	ids := make([]any, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		id, ok := findAlias(q, "artist", p)
		if !ok || slices.Contains(ids[:i], any(id)) || strings.HasPrefix(Key(p), "the ") || len(textnorm.CreditParts(p)) > 1 {
			return nil, 0
		}
		parts[i], ids[i] = p, id
	}
	whole, known := findAlias(q, "artist", name)
	if known && ownArtist(q, whole, ids[0].(int64)) {
		return nil, 0
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	var together, played int
	if q.QueryRow(`SELECT EXISTS (SELECT 1 FROM track_artists WHERE artist_id IN (`+in+`) GROUP BY track_id HAVING count(*)=?)`, append(slices.Clone(ids), len(ids))...).Scan(&together) == nil && together == 1 {
		return parts, whole
	}
	if !known && q.QueryRow(`SELECT count(DISTINCT x.artist_id) FROM track_artists x JOIN track_stats s ON s.track_id=x.track_id WHERE x.artist_id IN (`+in+`)`, ids...).Scan(&played) == nil && played == len(ids) {
		return parts, 0
	}
	return nil, 0
}

// ownArtist: something says that this "A, B" is an artist of its own: someone chose its picture or links, or it has a
// MusicBrainz id while A has another one. An id alone says nothing: earlier versions gave "A, B" the id of A.
func ownArtist(q execer, whole, first int64) (own bool) {
	return q.QueryRow(`SELECT EXISTS (SELECT 1 FROM settings WHERE k=?3) OR EXISTS (SELECT 1 FROM links WHERE kind='artist' AND item_id=?1)
		OR EXISTS (SELECT 1 FROM artists a JOIN artists b ON b.id=?2 WHERE a.id=?1 AND a.mbid!='' AND b.mbid!='')`, whole, first, ownPictureKey("artist", whole)).Scan(&own) == nil && own
}

// chosenName: the user merged or renamed the artist with this name, or gave an artist this name.
func chosenName(q execer, name string) bool {
	id, ok := findAlias(q, "artist", name)
	var now string
	var typed bool
	return ok && q.QueryRow(`SELECT name, EXISTS (SELECT 1 FROM aliases WHERE kind='artist' AND item_id=?1 AND key=?2 AND source='manual') FROM artists WHERE id=?1`,
		id, Key(name)).Scan(&now, &typed) == nil && (typed || Key(now) != Key(name))
}

// StoredCredit is an artist such as "A, B" or "A & B" that is probably the artists in Names. Sure: they are credited
// together elsewhere, and the joined name has no MusicBrainz id. Otherwise it is only a guess.
type StoredCredit struct {
	ID    int64    `json:"id"`
	Name  string   `json:"name"`
	Names []string `json:"names"`
	Image string   `json:"image,omitempty"`
	Plays int      `json:"plays"`
	Sure  bool     `json:"sure"`
}

// StoredCredits finds artists that were stored as one name but look like several, the sure ones first. It only
// suggests: what happens to new listens is up to splitCredit, which is stricter.
func (s *Store) StoredCredits() ([]StoredCredit, error) {
	rows, err := s.DB.Query(`SELECT a.id,a.name,coalesce(a.image,''),coalesce((SELECT sum(s.plays) FROM track_artists x JOIN track_stats s ON s.track_id=x.track_id WHERE x.artist_id=a.id),0) AS plays
		FROM artists a ORDER BY plays DESC, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, sure, maybe := []StoredCredit{}, []StoredCredit{}, []StoredCredit{}
	for rows.Next() {
		var c StoredCredit
		if err := rows.Scan(&c.ID, &c.Name, &c.Image, &c.Plays); err != nil {
			return nil, err
		}
		if len(textnorm.Joiners(c.Name)) > 0 {
			all = append(all, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, c := range all {
		if c.Names, c.Sure = joinedParts(s.DB, c.ID, c.Name); c.Names == nil {
			continue
		}
		if c.Sure {
			sure = append(sure, c)
		} else {
			maybe = append(maybe, c)
		}
	}
	return append(sure, maybe...), nil
}

// joinedParts returns the artists that the stored artist name seems to be, or nil when it looks like one act.
// Between "&" and the like every part has to be a known artist; after a comma a part may be new.
func joinedParts(q execer, id int64, name string) (names []string, sure bool) {
	seps := textnorm.Joiners(name)
	if len(seps) == 0 || len(seps) > 16 || splitRule(q, name) != nil || !onlyJoined(q, id, name) {
		return nil, false
	}
	starts, ends := []int{0}, []int{}
	for _, l := range seps {
		starts, ends = append(starts, l[1]), append(ends, l[0])
	}
	ends = append(ends, len(name))
	comma := func(sep int) bool { return name[seps[sep][0]] == ',' }

	type part struct {
		first, last int // which pieces of the name
		id          int64
	}
	var parts []part
	for i := 0; i < len(starts); {
		p := part{i, i, 0}
		for j := len(ends) - 1; j >= i; j-- { // the longest name that is an artist: "A & B" in "A & B & C"
			if i == 0 && j == len(ends)-1 {
				continue
			}
			other, ok := findAlias(q, "artist", name[starts[i]:ends[j]])
			if !ok {
				continue
			}
			if other == id {
				return nil, false
			}
			if j > i {
				var now string
				if q.QueryRow(`SELECT name FROM artists WHERE id=?`, other).Scan(&now) != nil {
					continue
				}
				if more, _ := joinedParts(q, other, now); more != nil {
					continue // looks like several artists itself
				}
			}
			p = part{i, j, other}
			break
		}
		parts, i = append(parts, p), p.last+1
	}

	// between two commas: with an unknown artist in it, "A & B" stays one name
	var whole []part
	for i := 0; i < len(parts); {
		j, unknown := i, parts[i].id == 0
		for j+1 < len(parts) && !comma(parts[j].last) {
			j++
			unknown = unknown || parts[j].id == 0
		}
		if j > i && unknown {
			whole = append(whole, part{parts[i].first, parts[j].last, 0})
		} else {
			whole = append(whole, parts[i:j+1]...)
		}
		i = j + 1
	}
	if len(whole) < 2 || len(whole) > 8 {
		return nil, false
	}

	var ids []any
	seen, known, bandlike, commas := map[string]bool{}, 0, false, false
	for i, p := range whole {
		n := strings.TrimSpace(name[starts[p.first]:ends[p.last]])
		if n == "" || len(n) > 120 || seen[Key(n)] || strings.Count(n, "(") != strings.Count(n, ")") {
			return nil, false
		}
		seen[Key(n)] = true
		if p.id != 0 {
			if slices.Contains(ids, any(p.id)) {
				return nil, false
			}
			ids, known = append(ids, p.id), known+1
		}
		names = append(names, n)
		commas = commas || i > 0 && comma(p.first-1)
		bandlike = bandlike || i > 0 && strings.HasPrefix(Key(n), "the ")
	}
	bandlike = bandlike || commas && slices.ContainsFunc(whole, func(p part) bool { return p.last > p.first })
	if known == 0 && (bandlike || slices.ContainsFunc(seps, func(l []int) bool { return strings.TrimSpace(name[l[0]:l[1]]) != "," })) {
		return nil, false // "Tyler, The Creator", "Earth, Wind & Fire": the usual ways to write one act
	}
	if ownArtist(q, id, whole[0].id) || besideOthers(q, id, ids) { // an unknown first artist has id 0
		return nil, false
	}
	return names, known == len(whole) && !bandlike && !hasMBID(q, id) && creditedTogether(q, ids)
}

// onlyJoined: nobody merged, renamed or named this artist, and its other spellings only join the same artists in another way.
func onlyJoined(q execer, id int64, name string) bool {
	var merged bool
	var raw string
	if q.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges WHERE kind='artist' AND into_id=?1) OR EXISTS (SELECT 1 FROM aliases WHERE kind='artist' AND item_id=?1 AND source='manual'),
		(SELECT json_group_array(alias) FROM aliases WHERE kind='artist' AND item_id=?1)`, id).Scan(&merged, &raw) != nil || merged {
		return false
	}
	var spellings []string
	if json.Unmarshal([]byte(raw), &spellings) != nil {
		return false
	}
	parts := func(s string) []string {
		var out []string
		for _, p := range textnorm.CreditParts(s) {
			out = append(out, Key(p))
		}
		return out
	}
	want := parts(name)
	return !slices.ContainsFunc(spellings, func(s string) bool { return !slices.Equal(parts(s), want) })
}

// besideOthers: the artist stands next to someone else on a track, the way a duo or band does.
func besideOthers(q execer, id int64, parts []any) (yes bool) {
	err := q.QueryRow(`SELECT EXISTS (SELECT 1 FROM track_artists a JOIN track_artists b ON b.track_id=a.track_id AND b.artist_id!=a.artist_id
		WHERE a.artist_id=? AND b.artist_id NOT IN (0`+strings.Repeat(",?", len(parts))+`))`, append([]any{id}, parts...)...).Scan(&yes)
	return err != nil || yes
}

// hasMBID: MusicBrainz may know this name as an act of its own. Not certain, earlier versions gave "A, B" the id of A, so someone has to look.
func hasMBID(q execer, id int64) (yes bool) {
	return q.QueryRow(`SELECT coalesce(mbid,'')!='' FROM artists WHERE id=?`, id).Scan(&yes) != nil || yes
}

func creditedTogether(q execer, ids []any) (yes bool) {
	return q.QueryRow(`SELECT EXISTS (SELECT 1 FROM track_artists WHERE artist_id IN (0`+strings.Repeat(",?", len(ids))+`) GROUP BY track_id HAVING count(*)=?)`,
		append(slices.Clone(ids), len(ids))...).Scan(&yes) == nil && yes
}

// KeepWhole remembers that a name such as "A, B" is one artist: it is not suggested any more and new listens stay whole. undo forgets that.
func (s *Store) KeepWhole(id int64, undo bool) error {
	var name string
	if err := s.DB.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&name); errors.Is(err, sql.ErrNoRows) {
		return ErrItemGone
	} else if err != nil {
		return err
	}
	rule, err := json.Marshal([]string{name})
	if err != nil {
		return err
	}
	if undo {
		_, err = s.DB.Exec(`DELETE FROM artist_splits WHERE key=? AND names=?`, Key(name), string(rule))
	} else {
		_, err = s.DB.Exec(`INSERT INTO artist_splits(key,names) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET names=excluded.names`, Key(name), string(rule))
	}
	return err
}

func artistByMBID(q execer, mbid string) (id int64, ok bool) {
	if mbid == "" {
		return 0, false
	}
	err := q.QueryRow(`SELECT id FROM artists WHERE mbid=?`, mbid).Scan(&id)
	return id, err == nil
}

// isCreditWith: artist id is stored under a credit such as "A, B" that has name as one of its parts.
func isCreditWith(q execer, id int64, name string) bool {
	var stored string
	if q.QueryRow(`SELECT name FROM artists WHERE id=?`, id).Scan(&stored) != nil {
		return false
	}
	parts := textnorm.CreditParts(stored)
	return len(parts) > 1 && slices.ContainsFunc(parts, func(p string) bool { return Key(p) == Key(name) })
}
