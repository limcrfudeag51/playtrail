package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"playtrail/internal/textnorm"
)

// Listen is one scrobble in source-neutral form; every importer and the LB endpoint produce this.
type Listen struct {
	Artists     []string // first = primary
	ArtistMBIDs []string
	Track       string
	Album       string
	TrackMBID   string
	AlbumMBID   string
	TS          int64
	Client      string
	Duration    int // seconds, 0 = unknown
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func findAlias(q execer, kind, name string) (int64, bool) {
	var id int64
	err := q.QueryRow(`SELECT item_id FROM aliases WHERE kind=? AND key=? ORDER BY is_primary DESC LIMIT 1`, kind, Key(name)).Scan(&id)
	return id, err == nil
}

func addAlias(q execer, kind string, id int64, alias, source string, primary bool) error {
	p := 0
	if primary {
		p = 1
	}
	_, err := q.Exec(`INSERT OR IGNORE INTO aliases(kind,item_id,alias,key,source,is_primary) VALUES(?,?,?,?,?,?)`, kind, id, alias, Key(alias), source, p)
	return err
}

func findArtist(q execer, name, mbid string) (int64, bool) {
	if mbid != "" {
		var id int64
		if q.QueryRow(`SELECT id FROM artists WHERE mbid=?`, mbid).Scan(&id) == nil {
			return id, true
		}
	}
	return findAlias(q, "artist", name)
}

func findOrCreateArtist(q execer, name, mbid string) (int64, error) {
	if id, ok := findArtist(q, name, mbid); ok {
		if mbid != "" { // created earlier without an MBID: fill it in (the MBID must not belong to another item yet)
			_, _ = q.Exec(`UPDATE artists SET mbid=?1 WHERE id=?2 AND mbid IS NULL AND NOT EXISTS (SELECT 1 FROM artists WHERE mbid=?1)`, mbid, id)
		}
		return id, nil
	}
	r, err := q.Exec(`INSERT INTO artists(name,mbid) VALUES(?,?)`, name, nullStr(mbid))
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, addAlias(q, "artist", id, name, "scrobble", true)
}

// FirstArtist finds the artist that the first name of a stored listen belongs to, the way a scrobble does.
// name is the name it was found by: the first part when the user split that artist.
func (s *Store) FirstArtist(l Listen) (id int64, name string, ok bool) {
	names, mbids := cleanArtists(l.Artists, l.ArtistMBIDs)
	names, mbids = expandSplits(s.DB, names, mbids)
	if len(names) == 0 {
		return 0, "", false
	}
	id, ok = findArtist(s.DB, names[0], mbids[0])
	return id, names[0], ok
}

func findOrCreateAlbum(q execer, title, mbid string, artistID int64) (int64, error) {
	if mbid != "" {
		var id int64
		if q.QueryRow(`SELECT id FROM albums WHERE mbid=?`, mbid).Scan(&id) == nil {
			return id, nil
		}
	}
	var id int64
	err := q.QueryRow(`SELECT a.item_id FROM aliases a JOIN album_artists aa ON aa.album_id=a.item_id
		WHERE a.kind='album' AND a.key=? AND aa.artist_id=? LIMIT 1`, Key(title), artistID).Scan(&id)
	if err == nil {
		if mbid != "" {
			_, _ = q.Exec(`UPDATE albums SET mbid=? WHERE id=? AND mbid IS NULL`, mbid, id)
		}
		return id, nil
	}
	r, err := q.Exec(`INSERT INTO albums(title,mbid) VALUES(?,?)`, title, nullStr(mbid))
	if err != nil {
		return 0, err
	}
	id, _ = r.LastInsertId()
	if err := addAlias(q, "album", id, title, "scrobble", true); err != nil {
		return 0, err
	}
	_, err = q.Exec(`INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) VALUES(?,?,1)`, id, artistID)
	return id, err
}

func findOrCreateTrack(q execer, title, mbid string, albumID int64, dur int) (int64, error) {
	var id int64
	err := q.QueryRow(`SELECT a.item_id FROM aliases a JOIN tracks t ON t.id=a.item_id
		WHERE a.kind='track' AND a.key=? AND t.album_id=? LIMIT 1`, Key(title), albumID).Scan(&id)
	if err == nil {
		if dur > 0 {
			_, _ = q.Exec(`UPDATE tracks SET duration=? WHERE id=? AND duration=0`, dur, id)
		}
		if mbid != "" {
			_, _ = q.Exec(`UPDATE OR IGNORE tracks SET mbid=? WHERE id=? AND (mbid IS NULL OR mbid='')`, mbid, id)
		}
		return id, nil
	}
	r, err := q.Exec(`INSERT INTO tracks(title,album_id,mbid,duration) VALUES(?,?,?,?)`, title, albumID, nullStr(mbid), dur)
	if err != nil {
		// recording MBID already used by another album's track: keep going without it
		r, err = q.Exec(`INSERT INTO tracks(title,album_id,duration) VALUES(?,?,?)`, title, albumID, dur)
		if err != nil {
			return 0, err
		}
	}
	id, _ = r.LastInsertId()
	return id, addAlias(q, "track", id, title, "scrobble", true)
}

// ErrInvalid is returned for scrobbles missing mandatory fields.
var ErrInvalid = errors.New("listen needs artist, track and timestamp")

// resolve finds or creates artist(s), album and track for a listen, and links them.
// bestVersion orders versions of a track t: one whose album has a cover first, then the most played, then the oldest,
// so a report without an album lands on the real album instead of a loose one named after the track.
const bestVersion = `(SELECT coalesce(image,'')='' FROM albums WHERE id=t.album_id), coalesce((SELECT plays FROM track_stats WHERE track_id=t.id),0) DESC, t.id`

func resolve(tx *sql.Tx, l Listen) (int64, error) {
	l.Artists, l.ArtistMBIDs = expandSplits(tx, l.Artists, l.ArtistMBIDs)
	ids := make([]int64, 0, len(l.Artists))
	for i, name := range l.Artists {
		mbid := ""
		if i < len(l.ArtistMBIDs) {
			mbid = l.ArtistMBIDs[i]
		}
		id, err := findOrCreateArtist(tx, strings.TrimSpace(name), mbid)
		if err != nil {
			return 0, err
		}
		ids = append(ids, id)
	}
	album := strings.TrimSpace(l.Album)
	if album == "" {
		// no release sent (some apps): reuse the album this track already has instead of inventing one named after it
		var known string
		if tx.QueryRow(`SELECT al.title FROM tracks t JOIN albums al ON al.id=t.album_id JOIN track_artists ta ON ta.track_id=t.id
			WHERE t.title COLLATE LGFOLD = ? AND ta.artist_id=? ORDER BY `+bestVersion+` LIMIT 1`, l.Track, ids[0]).Scan(&known) == nil {
			album = known
		} else {
			album = l.Track
		}
	}
	albumID, err := findOrCreateAlbum(tx, album, l.AlbumMBID, ids[0])
	if err != nil {
		return 0, err
	}
	trackID, err := findOrCreateTrack(tx, l.Track, l.TrackMBID, albumID, l.Duration)
	if err != nil {
		return 0, err
	}
	for i, id := range ids {
		p := 0
		if i == 0 {
			p = 1
		}
		if _, err = tx.Exec(`INSERT OR IGNORE INTO track_artists(track_id,artist_id,is_primary) VALUES(?,?,?)`, trackID, id, p); err != nil {
			return 0, err
		}
		if _, err = tx.Exec(`INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) VALUES(?,?,0)`, albumID, id); err != nil {
			return 0, err
		}
	}
	return trackID, nil
}

// AddListen stores a scrobble. added=false means it already existed (same track, same second).
func (s *Store) AddListen(l Listen) (added bool, trackID int64, err error) { return s.addListen(l, 0) }

// AddListenNear is AddListen for imports: a listen of the same track within `window` seconds of an
// existing one counts as a duplicate (different exports disagree by a few seconds).
func (s *Store) AddListenNear(l Listen, window int64) (bool, error) {
	ok, _, err := s.addListen(l, window)
	return ok, err
}

func (s *Store) addListen(l Listen, window int64) (added bool, trackID int64, err error) {
	l.Track = strings.TrimSpace(l.Track)
	l.Artists, l.ArtistMBIDs = cleanArtists(l.Artists, l.ArtistMBIDs)
	if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 {
		return false, 0, ErrInvalid
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()
	// check first: a duplicate must not leave a new (empty) album or track behind
	if window > 0 {
		if dup, err := nearDuplicate(tx, l, window); err != nil || dup {
			return false, 0, err
		}
	}
	if trackID, err = resolve(tx, l); err != nil {
		return false, 0, err
	}
	res, err := tx.Exec(`INSERT OR IGNORE INTO listens(track_id,ts,client,duration) VALUES(?,?,?,?)`, trackID, l.TS, l.Client, nullDur(l.Duration))
	if err != nil {
		return false, 0, err
	}
	n, _ := res.RowsAffected()
	return n > 0, trackID, tx.Commit()
}

func nullDur(d int) any {
	if d <= 0 {
		return nil
	}
	return d
}

// AddListensBatch stores valid non-duplicate listens inside one database transaction.
func (s *Store) AddListensBatch(listens []Listen, window int64) (added, invalid int, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for _, l := range listens {
		l.Track = strings.TrimSpace(l.Track)
		l.Artists, l.ArtistMBIDs = cleanArtists(l.Artists, l.ArtistMBIDs)
		if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 {
			invalid++
			continue
		}
		if window > 0 {
			dup, err := nearDuplicate(tx, l, window)
			if err != nil {
				return 0, 0, err
			}
			if dup {
				continue
			}
		}
		trackID, err := resolve(tx, l)
		if err != nil {
			return 0, 0, err
		}
		res, err := tx.Exec(`INSERT OR IGNORE INTO listens(track_id,ts,client,duration) VALUES(?,?,?,?)`, trackID, l.TS, l.Client, nullDur(l.Duration))
		if err != nil {
			return 0, 0, err
		}
		n, _ := res.RowsAffected()
		if n > 0 {
			added++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return added, invalid, nil
}

// FindNowPlaying looks up an existing track for a now-playing ping without inserting catalog rows.
func (s *Store) FindNowPlaying(l Listen) (trackID, albumID int64, sub, img string, ok bool) {
	l.Track = strings.TrimSpace(l.Track)
	l.Artists, _ = cleanArtists(l.Artists, nil)
	if l.Track == "" || len(l.Artists) == 0 {
		return 0, 0, "", "", false
	}
	leadKey := Key(textnorm.LeadArtist(l.Artists[0]))
	firstKey := Key(l.Artists[0])
	var albImg sql.NullString
	alb := strings.TrimSpace(l.Album)
	err := s.DB.QueryRow(`SELECT t.id, al.id, coalesce(al.image,'')
		FROM tracks t
		JOIN albums al ON al.id=t.album_id
		JOIN aliases kt ON kt.kind='track' AND kt.item_id=t.id AND kt.key=?
		JOIN track_artists ta ON ta.track_id=t.id
		JOIN aliases ka ON ka.kind='artist' AND ka.item_id=ta.artist_id AND ka.key IN (?,?)
		ORDER BY CASE WHEN ?='' THEN 1 WHEN al.title COLLATE LGFOLD = ? THEN 0 ELSE 1 END, `+bestVersion+`
		LIMIT 1`, Key(l.Track), firstKey, leadKey, alb, alb).
		Scan(&trackID, &albumID, &albImg)
	if err != nil {
		return 0, 0, "", "", false
	}
	var artistSub sql.NullString
	_ = s.DB.QueryRow(`SELECT `+artistNames+` FROM tracks t WHERE t.id=?`, trackID).Scan(&artistSub)
	return trackID, albumID, artistSub.String, albImg.String, true
}

// expandSplits replaces an artist name the user split earlier ("A, B") by its parts.
func expandSplits(q execer, names, mbids []string) ([]string, []string) {
	var outN, outM []string
	for i, n := range names {
		var raw string
		if q.QueryRow(`SELECT names FROM artist_splits WHERE key=?`, Key(n)).Scan(&raw) == nil {
			var parts []string
			if json.Unmarshal([]byte(raw), &parts) == nil && len(parts) > 0 {
				for _, p := range parts {
					outN, outM = append(outN, p), append(outM, "")
				}
				continue
			}
		}
		m := ""
		if i < len(mbids) {
			m = mbids[i]
		}
		outN, outM = append(outN, n), append(outM, m)
	}
	return outN, outM
}

// cleanArtists drops blank names (and their MBIDs) so "   " never becomes an artist.
func cleanArtists(names, mbids []string) ([]string, []string) {
	var outN, outM []string
	for i, n := range names {
		if n = strings.TrimSpace(n); n == "" {
			continue
		}
		m := ""
		if i < len(mbids) {
			m = mbids[i]
		}
		outN, outM = append(outN, n), append(outM, m)
	}
	return outN, outM
}

// nearDuplicate reports whether the same folded title by an existing/lead artist was already
// listened to within `window` seconds, regardless of album spelling differences.
func nearDuplicate(tx *sql.Tx, l Listen, window int64) (bool, error) {
	rows, err := tx.Query(`SELECT t.title, a.name FROM listens x JOIN tracks t ON t.id=x.track_id
		JOIN track_artists ta ON ta.track_id=t.id JOIN artists a ON a.id=ta.artist_id WHERE x.ts BETWEEN ? AND ?`, l.TS-window, l.TS+window)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	wantTitle := textnorm.Fold(l.Track)
	for rows.Next() {
		var title, name string
		if err := rows.Scan(&title, &name); err != nil {
			return false, err
		}
		if textnorm.Fold(title) != wantTitle {
			continue
		}
		gotFull := textnorm.Fold(name)
		gotLead := textnorm.Fold(textnorm.LeadArtist(name))
		for _, a := range l.Artists {
			if gotFull == textnorm.Fold(a) || (gotLead != "" && gotLead == textnorm.Fold(textnorm.LeadArtist(a))) {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}

// PlayKey is the key PlaysBetween counts by: the title and the lead artist, without case or accents.
func PlayKey(artist, track string) string {
	return textnorm.Fold(strings.TrimSpace(textnorm.LeadArtist(artist))) + "\x00" + textnorm.Fold(strings.TrimSpace(track))
}

// PlaysBetween counts the listens per PlayKey from `from` up to `to`. A listen counts once for each of its artists.
func (s *Store) PlaysBetween(from, to int64) (map[string]int, error) {
	rows, err := s.DB.Query(`SELECT t.title, a.name FROM listens x JOIN tracks t ON t.id=x.track_id
		JOIN track_artists ta ON ta.track_id=t.id JOIN artists a ON a.id=ta.artist_id WHERE x.ts>=? AND x.ts<?`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var title, name string
		if err := rows.Scan(&title, &name); err != nil {
			return nil, err
		}
		out[PlayKey(name, title)]++
	}
	return out, rows.Err()
}
