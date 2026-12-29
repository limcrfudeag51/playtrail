package store

import (
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Loved songs are kept by name, like Last.fm does: the same song on two albums is loved on both, and a song that is not
// in the library yet gets its heart when it is played. They stand on their own; loved_on keeps per service what it
// knows of them, for the services the user chose to keep in step.

// Loved is a song someone loves.
type Loved struct {
	Artists []string
	Title   string
	At      int64
}

// LovedChange is something a service has yet to be told, or a song it no longer has.
type LovedChange struct {
	Artist, Title string
	Love          bool
	at            int64
	artistKey     string
	titleKey      string
	seen          bool
}

// lovedAmong reports which of these tracks are loved.
func (s *Store) lovedAmong(ids []int64) (map[int64]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	in := strings.Trim(strings.ReplaceAll(fmt.Sprint(ids), " ", ","), "[]")
	// CROSS JOIN keeps the order: from these few tracks to the loved songs, not from every loved song to the tracks
	found, err := column[int64](s.DB.Query(`SELECT DISTINCT kt.item_id FROM aliases kt
		CROSS JOIN track_artists lt ON lt.track_id=kt.item_id
		CROSS JOIN aliases ka ON ka.kind='artist' AND ka.item_id=lt.artist_id
		CROSS JOIN loved lv ON lv.artist_key=ka.key AND lv.title_key=kt.key AND lv.want=1
		WHERE kt.kind='track' AND kt.item_id IN (` + in + `)`))
	out := make(map[int64]bool, len(found))
	for _, id := range found {
		out[id] = true
	}
	return out, err
}

func (s *Store) markLovedItems(items []Item, err error) ([]Item, error) {
	if err != nil {
		return items, err
	}
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	loved, err := s.lovedAmong(ids)
	for i := range items {
		items[i].Loved = loved[items[i].ID]
	}
	return items, err
}

func (s *Store) markLovedPlays(plays []Play, err error) ([]Play, error) {
	if err != nil {
		return plays, err
	}
	ids := make([]int64, len(plays))
	for i, p := range plays {
		ids[i] = p.TrackID
	}
	loved, err := s.lovedAmong(ids)
	for i := range plays {
		plays[i].Loved = loved[plays[i].TrackID]
	}
	return plays, err
}

// LovedOf lists which of these tracks are loved.
func (s *Store) LovedOf(ids []int64) ([]int64, error) {
	loved, err := s.lovedAmong(ids)
	return slices.AppendSeq([]int64{}, maps.Keys(loved)), err
}

// SetLoved loves a track, or stops loving it.
func (s *Store) SetLoved(trackID int64, love bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var artist, title string
	if err := tx.QueryRow(`SELECT a.name,t.title FROM tracks t JOIN track_artists ta ON ta.track_id=t.id JOIN artists a ON a.id=ta.artist_id
		WHERE t.id=? ORDER BY ta.is_primary DESC,a.id LIMIT 1`, trackID).Scan(&artist, &title); err != nil {
		return err
	}
	now := time.Now().Unix()
	// the rows of this song under any of its spellings
	const same = `(artist_key,title_key) IN (SELECT ka.key,kt.key FROM aliases kt JOIN track_artists ta ON ta.track_id=kt.item_id
		JOIN aliases ka ON ka.kind='artist' AND ka.item_id=ta.artist_id WHERE kt.kind='track' AND kt.item_id=?2)`
	want := map[bool]int{true: 1}[love]
	const others = `(artist_key,title_key) IN (SELECT artist_key,title_key FROM loved WHERE want<>?3 AND ` + same + `)`
	if _, err := tx.Exec(`UPDATE loved_on SET sent=0,at=?1 WHERE `+others, now, trackID, want); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE loved SET want=?3,at=?1 WHERE want<>?3 AND `+same, now, trackID, want); err != nil {
		return err
	}
	if !love {
		if err := forgetUnloved(tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err := tx.Exec(`INSERT INTO loved(artist_key,title_key,artist,title,at) SELECT ?3,?4,?5,?6,?1 WHERE NOT EXISTS (SELECT 1 FROM loved WHERE `+same+`)`,
		now, trackID, Key(artist), Key(title), artist, title); err != nil {
		return err
	}
	return tx.Commit()
}

// forgetUnloved drops the songs that are unloved here and that no service knows of any more.
func forgetUnloved(tx *sql.Tx) error {
	_, err := tx.Exec(`DELETE FROM loved WHERE want=0 AND NOT EXISTS (SELECT 1 FROM loved_on o WHERE o.artist_key=loved.artist_key AND o.title_key=loved.title_key)`)
	return err
}

// MergeLoved takes over the loved songs of a service. With all, the list is complete: what the service had before and
// is missing now was unloved there. What it has yet to be told always stays. It reports whether anything changed here.
func (s *Store) MergeLoved(service string, songs []Loved, all bool) (changed bool, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	_, changed, err = takeLoved(tx, service, songs, true)
	if err == nil && all {
		var dropped bool
		_, dropped, err = dropUnloved(tx, service, -1)
		changed = changed || dropped
	}
	if err != nil {
		return false, err
	}
	return changed, tx.Commit()
}

// MergeNewestLoved does the same with only the newest part of the list, when that explains why the list there grew by
// this many songs (or shrank). If not it changes nothing and done is false: more of the list is needed.
func (s *Store) MergeNewestLoved(service string, songs []Loved, grew int) (changed, done bool, err error) {
	if len(songs) == 0 {
		return false, false, nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	added, changed, err := takeLoved(tx, service, songs, false)
	if err != nil {
		return false, false, err
	}
	gone, dropped, err := dropUnloved(tx, service, songs[len(songs)-1].At)
	if err != nil || added-gone != grew {
		return false, false, err
	}
	return changed || dropped, true, tx.Commit()
}

// takeLoved gives these songs a heart and remembers them in loved_seen. added is how many were not known to be on the service.
func takeLoved(tx *sql.Tx, service string, songs []Loved, whole bool) (added int, changed bool, err error) {
	if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS loved_seen (artist_key TEXT, title_key TEXT, PRIMARY KEY(artist_key,title_key)) WITHOUT ROWID; DELETE FROM loved_seen`); err != nil {
		return 0, false, err
	}
	now := time.Now().Unix()
	for _, x := range songs {
		names, _ := cleanArtists(x.Artists, nil)
		title := strings.TrimSpace(x.Title)
		names, _, _ = splitCredit(tx, Listen{Artists: names, Track: title})
		if len(names) == 0 || title == "" {
			continue
		}
		ak, tk := Key(names[0]), Key(title)
		var here, want, sent, there bool
		var at, atThere int64
		if err := tx.QueryRow(`SELECT count(*),coalesce(max(l.want),0),coalesce(max(l.at),0),coalesce(max(o.sent),0),coalesce(max(o.seen),0),coalesce(max(o.at),0)
			FROM loved l LEFT JOIN loved_on o ON o.service=?1 AND o.artist_key=l.artist_key AND o.title_key=l.title_key WHERE l.artist_key=?2 AND l.title_key=?3`,
			service, ak, tk).Scan(&here, &want, &at, &sent, &there, &atThere); err != nil {
			return 0, false, err
		}
		if x.At == 0 { // this service does not say when
			x.At = atThere
			if !there {
				x.At = now
			}
		}
		switch {
		case !here:
			if _, err := tx.Exec(`INSERT INTO loved(artist_key,title_key,artist,title,at) VALUES(?,?,?,?,?)`, ak, tk, names[0], title, x.At); err != nil {
				return 0, false, err
			}
			want, sent, changed = true, true, true
		case want: // loved on both sides
			sent = true
			if !whole && there { // loved there in 2 spellings: the older one may be further down the list
				x.At = min(x.At, atThere)
			}
		case x.At > at && (sent || atThere == 0): // loved again there after it was unloved here
			if _, err := tx.Exec(`UPDATE loved SET want=1,at=?1 WHERE artist_key=?2 AND title_key=?3`, x.At, ak, tk); err != nil {
				return 0, false, err
			}
			if err := tellOthers(tx, service, ak, tk, x.At); err != nil {
				return 0, false, err
			}
			want, sent, changed = true, true, true
		}
		if want {
			atThere = x.At
		} else {
			atThere = at // the moment it was unloved here
		}
		if _, err := tx.Exec(`INSERT INTO loved_on(service,artist_key,title_key,at,sent,seen) VALUES(?,?,?,?,?,1)
			ON CONFLICT DO UPDATE SET at=excluded.at,sent=excluded.sent,seen=1`, service, ak, tk, atThere, sent); err != nil {
			return 0, false, err
		}
		if !there {
			added++
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO loved_seen VALUES(?,?)`, ak, tk); err != nil {
			return 0, false, err
		}
	}
	return added, changed, nil
}

// tellOthers notes that the other services have to hear about this song again.
func tellOthers(tx *sql.Tx, service, artistKey, titleKey string, at int64) error {
	_, err := tx.Exec(`UPDATE loved_on SET sent=0,at=? WHERE service<>? AND artist_key=? AND title_key=?`, at, service, artistKey, titleKey)
	return err
}

// missing is what a service had and is not in loved_seen: known there after the moment ?2, or -1 for all.
const missing = `FROM loved_on o JOIN loved l ON l.artist_key=o.artist_key AND l.title_key=o.title_key
	WHERE o.service=?1 AND o.at>?2 AND (o.artist_key,o.title_key) NOT IN (SELECT artist_key,title_key FROM loved_seen)
	AND (l.want=1 AND o.seen=1 AND o.sent=1 OR l.want=0 AND (o.sent=1 OR o.seen=1 AND ?2<0))`

// dropUnloved takes away the hearts after this moment that are missing from loved_seen; -1 is all of them. gone is how
// many were known to be on the service.
func dropUnloved(tx *sql.Tx, service string, after int64) (gone int, changed bool, err error) {
	songs, err := lovedChanges(tx.Query(`SELECT l.artist,l.title,l.want,l.at,l.artist_key,l.title_key,o.seen `+missing, service, after))
	if err != nil {
		return 0, false, err
	}
	now := time.Now().Unix()
	for _, c := range songs {
		if c.seen {
			gone++
		}
		if _, err := tx.Exec(`DELETE FROM loved_on WHERE service=? AND artist_key=? AND title_key=?`, service, c.artistKey, c.titleKey); err != nil {
			return 0, false, err
		}
		if !c.Love {
			continue
		}
		changed = true
		if _, err := tx.Exec(`UPDATE loved SET want=0,at=? WHERE artist_key=? AND title_key=?`, now, c.artistKey, c.titleKey); err != nil {
			return 0, false, err
		}
		if err := tellOthers(tx, service, c.artistKey, c.titleKey, now); err != nil {
			return 0, false, err
		}
	}
	if len(songs) == 0 {
		return 0, false, nil
	}
	return gone, changed, forgetUnloved(tx)
}

// LovedMissing lists the hearts that a service had and that are not in this whole list of it, without changing anything.
func (s *Store) LovedMissing(service string, songs []Loved) ([]LovedChange, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, _, err := takeLoved(tx, service, songs, true); err != nil {
		return nil, err
	}
	return lovedChanges(tx.Query(`SELECT l.artist,l.title,l.want,l.at,l.artist_key,l.title_key,o.seen `+missing+` AND l.want=1`, service, -1))
}

// ForgetLovedOn lets a service start over with these songs; the hearts stay.
func (s *Store) ForgetLovedOn(service string, songs []LovedChange) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range songs {
		if _, err := tx.Exec(`DELETE FROM loved_on WHERE service=? AND artist_key=? AND title_key=?`, service, c.artistKey, c.titleKey); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func lovedChanges(rows *sql.Rows, err error) ([]LovedChange, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LovedChange
	for rows.Next() {
		var c LovedChange
		if err := rows.Scan(&c.Artist, &c.Title, &c.Love, &c.at, &c.artistKey, &c.titleKey, &c.seen); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LovedUnsent lists what a service has yet to be told, oldest first.
func (s *Store) LovedUnsent(service string, limit int) ([]LovedChange, error) {
	return lovedChanges(s.DB.Query(`SELECT l.artist,l.title,l.want,l.at,l.artist_key,l.title_key,coalesce(o.seen,0) FROM loved l
		LEFT JOIN loved_on o ON o.service=? AND o.artist_key=l.artist_key AND o.title_key=l.title_key
		WHERE l.want=1 AND coalesce(o.sent,0)=0 OR l.want=0 AND o.sent=0 ORDER BY l.at LIMIT ?`, service, limit))
}

// LovedSent notes that a service was told, unless it changed here in the meantime.
func (s *Store) LovedSent(service string, c LovedChange) error {
	_, err := s.DB.Exec(`INSERT INTO loved_on(service,artist_key,title_key,at,sent) SELECT ?,artist_key,title_key,at,1 FROM loved
		WHERE artist_key=? AND title_key=? AND want=? AND at=? ON CONFLICT DO UPDATE SET sent=1,at=excluded.at`, service, c.artistKey, c.titleKey, c.Love, c.at)
	return err
}

// Is reports whether a song with this title by one of these artists is the one meant.
func (c LovedChange) Is(artists []string, title string) bool {
	return Key(title) == c.titleKey && slices.ContainsFunc(artists, func(a string) bool { return Key(a) == c.artistKey })
}

// ForgetLovedSync is for a service that is disconnected: the loved songs stand on their own again.
func (s *Store) ForgetLovedSync(service string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM loved_on WHERE service=?`, service); err != nil {
		return err
	}
	if err := forgetUnloved(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// LovedCount is how many songs are loved.
func (s *Store) LovedCount() (n int, err error) {
	err = s.DB.QueryRow(`SELECT count(*) FROM loved WHERE want=1`).Scan(&n)
	return
}

// LovedList lists the loved songs, the latest first. One that was never played here has no id. Last is when it was loved.
func (s *Store) LovedList(q string, limit, offset int) ([]Item, error) {
	if limit < 1 || limit > 200 {
		limit = 60
	}
	filter, args := ``, []any{}
	if q = typed(q); q != "" {
		filter = `AND (lgmatch(lv.title_key,?1)<9 OR lgmatch(lv.artist_key,?1)<9)`
		args = append(args, q)
	}
	rows, err := s.DB.Query(`WITH page AS MATERIALIZED (SELECT lv.* FROM loved lv WHERE lv.want=1 `+filter+`
			ORDER BY lv.at DESC,lv.artist_key,lv.title_key LIMIT `+fmt.Sprint(limit)+` OFFSET `+fmt.Sprint(max(0, offset))+`),
		found AS MATERIALIZED (SELECT p.*,(SELECT t.id FROM aliases kt CROSS JOIN track_artists lt ON lt.track_id=kt.item_id
			CROSS JOIN aliases ka ON ka.kind='artist' AND ka.item_id=lt.artist_id AND ka.key=p.artist_key
			CROSS JOIN tracks t ON t.id=kt.item_id WHERE kt.kind='track' AND kt.key=p.title_key ORDER BY `+bestVersion+` LIMIT 1) AS tid FROM page p)
		SELECT coalesce(t.id,0),coalesce(t.title,p.title),coalesce(`+artistRefs+`,p.artist),al.image,al.id,coalesce(st.plays,0),p.at
		FROM found p LEFT JOIN tracks t ON t.id=p.tid LEFT JOIN albums al ON al.id=t.album_id LEFT JOIN track_stats st ON st.track_id=t.id
		ORDER BY p.at DESC,p.artist_key,p.title_key`, args...)
	items, err := scanItems(rows, err, "loved")
	for i := range items {
		items[i].Loved = true
	}
	return items, err
}
