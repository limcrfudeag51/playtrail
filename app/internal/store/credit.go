package store

import (
	"encoding/json"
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

// splitRule returns the parts of an artist name the user split earlier.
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
// played on their own and "A, B" is new. "A & B", "A, B & C" and "A, The B" are left alone: too often that is one act.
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

// chosenName: the user merged or renamed the artist with this name, or gave an artist this name.
func chosenName(q execer, name string) bool {
	id, ok := findAlias(q, "artist", name)
	var now string
	var typed bool
	return ok && q.QueryRow(`SELECT name, EXISTS (SELECT 1 FROM aliases WHERE kind='artist' AND item_id=?1 AND key=?2 AND source='manual') FROM artists WHERE id=?1`,
		id, Key(name)).Scan(&now, &typed) == nil && (typed || Key(now) != Key(name))
}

// StoredCredit is an artist "A, B" that is really the artists in Names.
type StoredCredit struct {
	ID    int64
	Name  string
	Names []string
}

// StoredCredits finds artists stored as "A, B" while A and B are credited together elsewhere. An artist that
// also has other spellings was put together by the user, and is left out.
func (s *Store) StoredCredits() ([]StoredCredit, error) {
	rows, err := s.DB.Query(`SELECT a.id,a.name FROM artists a WHERE a.name LIKE '%, %'
		AND (SELECT count(DISTINCT key) FROM aliases WHERE kind='artist' AND item_id=a.id)=1 ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all, out []StoredCredit
	for rows.Next() {
		var c StoredCredit
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		all = append(all, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, c := range all {
		if parts, id := splitByLibrary(s.DB, c.Name); parts != nil && id == c.ID {
			c.Names = parts
			out = append(out, c)
		}
	}
	return out, nil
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
