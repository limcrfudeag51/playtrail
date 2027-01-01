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
// in the library yet gets its heart when it is played.

// Loved is a song someone loves.
type Loved struct {
	Artists []string
	Title   string
	At      int64
}

// LovedChange is something Last.fm has yet to be told.
type LovedChange struct {
	Artist, Title string
	Love          bool
	at            int64
	artistKey     string
	titleKey      string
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
		JOIN aliases ka ON ka.kind='artist' AND ka.item_id=ta.artist_id WHERE kt.kind='track' AND kt.item_id=?)`
	if !love {
		// Last.fm never had it: nothing to tell
		if _, err := tx.Exec(`DELETE FROM loved WHERE sent=0 AND fm=0 AND `+same, trackID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE loved SET want=0,sent=0,at=? WHERE want=1 AND `+same, now, trackID); err != nil {
			return err
		}
		return tx.Commit()
	}
	res, err := tx.Exec(`UPDATE loved SET sent=CASE want WHEN 0 THEN 0 ELSE sent END,at=CASE want WHEN 0 THEN ? ELSE at END,want=1 WHERE `+same, now, trackID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.Exec(`INSERT INTO loved(artist_key,title_key,artist,title,at) VALUES(?,?,?,?,?)`, Key(artist), Key(title), artist, title, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MergeLoved takes over the loved songs of Last.fm. With all, the list is complete: what Last.fm had before and is
// missing now was unloved there. What Last.fm has yet to be told always stays. It reports whether anything changed here.
func (s *Store) MergeLoved(songs []Loved, all bool) (changed bool, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	_, changed, err = takeLoved(tx, songs, true)
	// shortcut: an empty list removes nothing, in case Last.fm has a bad moment; so the very last heart has to go here as well
	if err == nil && all && len(songs) > 0 {
		var dropped bool
		_, dropped, err = dropUnloved(tx, -1)
		changed = changed || dropped
	}
	if err != nil {
		return false, err
	}
	return changed, tx.Commit()
}

// MergeNewestLoved does the same with only the newest part of the list, when that explains why the list there grew by
// this many songs (or shrank). If not it changes nothing and done is false: more of the list is needed.
func (s *Store) MergeNewestLoved(songs []Loved, grew int) (changed, done bool, err error) {
	if len(songs) == 0 {
		return false, false, nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	added, changed, err := takeLoved(tx, songs, false)
	if err != nil {
		return false, false, err
	}
	gone, dropped, err := dropUnloved(tx, songs[len(songs)-1].At)
	if err != nil || added-gone != grew {
		return false, false, err
	}
	return changed || dropped, true, tx.Commit()
}

// takeLoved gives these songs a heart and remembers them in loved_seen. added is how many were not known to be on Last.fm.
func takeLoved(tx *sql.Tx, songs []Loved, whole bool) (added int, changed bool, err error) {
	if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS loved_seen (artist_key TEXT, title_key TEXT, PRIMARY KEY(artist_key,title_key)) WITHOUT ROWID; DELETE FROM loved_seen`); err != nil {
		return 0, false, err
	}
	for _, x := range songs {
		names, _ := cleanArtists(x.Artists, nil)
		title := strings.TrimSpace(x.Title)
		names, _, _ = splitCredit(tx, Listen{Artists: names, Track: title})
		if len(names) == 0 || title == "" {
			continue
		}
		ak, tk := Key(names[0]), Key(title)
		var want, sent, there bool
		var at int64
		switch err := tx.QueryRow(`SELECT want,sent,fm,at FROM loved WHERE artist_key=? AND title_key=?`, ak, tk).Scan(&want, &sent, &there, &at); {
		case err == sql.ErrNoRows:
			_, err = tx.Exec(`INSERT INTO loved(artist_key,title_key,artist,title,at,sent,fm) VALUES(?,?,?,?,?,1,1)`, ak, tk, names[0], title, x.At)
			if err != nil {
				return 0, false, err
			}
			changed = true
		case err != nil:
			return 0, false, err
		case want || sent && x.At > at: // loved on both sides, or loved again there after it was told it is unloved
			if !whole && want && there { // loved there in 2 spellings: the older one may be further down the list
				x.At = min(x.At, at)
			}
			if _, err := tx.Exec(`UPDATE loved SET want=1,sent=1,fm=1,at=? WHERE artist_key=? AND title_key=?`, x.At, ak, tk); err != nil {
				return 0, false, err
			}
			changed = changed || !want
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

// dropUnloved takes away the hearts after this moment that are missing from loved_seen; -1 is all of them. gone is how
// many were known to be on Last.fm.
func dropUnloved(tx *sql.Tx, after int64) (gone int, changed bool, err error) {
	const missing = ` AND at>?1 AND (artist_key,title_key) NOT IN (SELECT artist_key,title_key FROM loved_seen)`
	const told, loved = `want=0 AND (sent=1 OR fm=1 AND ?1<0)` + missing, `want=1 AND fm=1 AND sent=1` + missing
	var hearts int
	if err := tx.QueryRow(`SELECT count(*) FILTER (WHERE fm=1),count(*) FILTER (WHERE want=1) FROM loved WHERE `+told+` OR `+loved, after).Scan(&gone, &hearts); err != nil {
		return 0, false, err
	}
	_, err = tx.Exec(`DELETE FROM loved WHERE `+told+` OR `+loved, after)
	return gone, hearts > 0, err
}

// LovedUnsent lists what Last.fm has yet to be told, oldest first.
func (s *Store) LovedUnsent(limit int) ([]LovedChange, error) {
	rows, err := s.DB.Query(`SELECT artist,title,want,at,artist_key,title_key FROM loved WHERE sent=0 ORDER BY at LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LovedChange
	for rows.Next() {
		var c LovedChange
		if err := rows.Scan(&c.Artist, &c.Title, &c.Love, &c.at, &c.artistKey, &c.titleKey); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LovedSent notes that Last.fm was told, unless it changed here in the meantime.
func (s *Store) LovedSent(c LovedChange) error {
	_, err := s.DB.Exec(`UPDATE loved SET sent=1 WHERE artist_key=? AND title_key=? AND want=? AND at=?`, c.artistKey, c.titleKey, c.Love, c.at)
	return err
}

// ForgetLovedSync makes the loved songs stand on their own again, for when Last.fm is disconnected.
func (s *Store) ForgetLovedSync() error {
	_, err := s.DB.Exec(`DELETE FROM loved WHERE want=0; UPDATE loved SET sent=0,fm=0`)
	return err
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
