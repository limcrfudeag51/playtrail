package store

import (
	"errors"
)

// DeleteListen removes one scrobble (a wrong or double one). track_stats follows via its trigger.
func (s *Store) DeleteListen(trackID, ts int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM listens WHERE track_id=? AND ts=?`, trackID, ts)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("listen not found")
	}
	if err := forget(tx, trackID, ts); err != nil {
		return err
	}
	// the delete trigger only lowers plays; first/last time must follow (sorting on "Recently played")
	if _, err := tx.Exec(`UPDATE track_stats SET first_ts=(SELECT min(ts) FROM listens WHERE track_id=?1), last_ts=(SELECT max(ts) FROM listens WHERE track_id=?1) WHERE track_id=?1 AND EXISTS (SELECT 1 FROM listens WHERE track_id=?1)`, trackID); err != nil {
		return err
	}
	return tx.Commit()
}

// Seconds adds up the listening time in [from,to) for everything, one artist or one album.
// Listens of tracks without a known length count as 0, so this is a lower bound.
func (s *Store) Seconds(from, to, artistID, albumID int64) (n int64, err error) {
	if to == 0 {
		to = 1 << 62
	}
	if from <= 0 && to >= 1<<62 && artistID == 0 && albumID == 0 { // everything: add up per track first, so each track is looked up once
		err = s.DB.QueryRow(`SELECT coalesce(sum(x.known + x.unknown*t.duration),0) FROM (
			SELECT track_id, coalesce(sum(duration),0) known, sum(duration IS NULL) unknown FROM listens GROUP BY track_id) x
			JOIN tracks t ON t.id=x.track_id`).Scan(&n)
		return
	}
	q := `SELECT coalesce(sum(coalesce(l.duration, t.duration, 0)),0) FROM listens l JOIN tracks t ON t.id=l.track_id WHERE l.ts>=? AND l.ts<?`
	args := []any{from, to}
	if artistID > 0 {
		q += ` AND l.track_id IN (SELECT track_id FROM track_artists WHERE artist_id=?)`
		args = append(args, artistID)
	}
	if albumID > 0 {
		q += ` AND t.album_id=?`
		args = append(args, albumID)
	}
	err = s.DB.QueryRow(q, args...).Scan(&n)
	return
}

// FirstListenTS is the time of the oldest listen (0 when there are none).
func (s *Store) FirstListenTS() (ts int64) {
	s.DB.QueryRow(`SELECT coalesce(min(ts),0) FROM listens`).Scan(&ts)
	return
}

// RangePlays returns up to `limit` listens in [from,to), oldest or newest first.
func (s *Store) RangePlays(from, to int64, newestFirst bool, limit int) ([]Play, error) {
	order := "ASC"
	if newestFirst {
		order = "DESC"
	}
	rows, err := s.DB.Query(`SELECT l.ts,l.client,t.id,t.title,`+artistRefs+`,al.id,al.image FROM listens l
		JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id
		WHERE l.ts>=? AND l.ts<? ORDER BY l.ts `+order+` LIMIT ?`, from, to, limit)
	return s.markLovedPlays(scanPlays(rows, err))
}

// Discoveries lists the artists whose very first listen falls in [from,to), most played (in that window) first.
func (s *Store) Discoveries(from, to int64, limit int) ([]Item, int, error) {
	rows, err := s.DB.Query(`SELECT a.id,a.name,NULL,a.image,NULL,sum(CASE WHEN l.ts<? THEN 1 ELSE 0 END) c,max(l.ts)
		FROM listens l JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id
		GROUP BY a.id HAVING min(l.ts)>=? AND min(l.ts)<? ORDER BY c DESC,a.name`, to, from, to)
	all, err := scanItems(rows, err, "artist")
	if err != nil {
		return nil, 0, err
	}
	total := len(all)
	if len(all) > limit {
		all = all[:limit]
	}
	return all, total, nil
}

// SkipGap: Tidal stamps a scrobble with the moment the track started, so a next track from the same app that
// starts sooner than this means the earlier one was skipped (Tidal still scrobbles a jump past the middle).
const SkipGap = 30

// DropSkipped removes the listens of client that were skipped, judged around the listen at ts: an earlier one
// within SkipGap seconds, or the one at ts itself when a later one follows within SkipGap. Returns how many went.
func (s *Store) DropSkipped(client string, ts int64) (int, error) {
	return s.dropSkipped(skipQ+` AND x.ts>? AND x.ts<? ORDER BY x.ts`, client, ts-SkipGap, ts+SkipGap)
}

// skipQ: each listen with the length of its track (from the listen, else the track; 0 when unknown).
const skipQ = `SELECT x.track_id, x.ts, COALESCE(NULLIF(x.duration,0), t.duration, 0) FROM listens x JOIN tracks t ON t.id=x.track_id WHERE x.client=?`

func (s *Store) dropSkipped(q string, args ...any) (int, error) {
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return 0, err
	}
	type key struct{ track, ts, dur int64 }
	var near []key
	for rows.Next() {
		var k key
		if rows.Scan(&k.track, &k.ts, &k.dur) == nil {
			near = append(near, k)
		}
	}
	rows.Close()
	var drop []key
	for i, k := range near {
		if i+1 == len(near) {
			break
		}
		// followed by another within the gap: skipped, unless the track is so short it really played (an intro or interlude)
		gap := near[i+1].ts - k.ts
		if gap < SkipGap && gap > 0 && (k.dur == 0 || gap*2 < k.dur) {
			drop = append(drop, k)
		}
	}
	for _, k := range drop {
		if err := s.DeleteListen(k.track, k.ts); err != nil {
			return 0, err
		}
	}
	return len(drop), nil
}
