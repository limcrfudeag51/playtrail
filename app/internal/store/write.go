package store

import (
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"

	"playtrail/internal/textnorm"
)

// Listen is one scrobble in source-neutral form; every importer and the LB endpoint produce this.
type Listen struct {
	Artists     []string // first = primary
	ArtistMBIDs []string
	Exact       bool // the source named every artist apart, so a comma in a name belongs to that name
	Track       string
	Album       string
	TrackMBID   string
	AlbumMBID   string
	TS          int64
	Client      string
	Duration    int  // seconds, 0 = unknown
	Own         bool // from an export of Playtrail itself: its times are exact, so only the same second is the same listen
}

type execer interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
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
	named, known := findAlias(q, "artist", name)
	if id, ok := artistByMBID(q, mbid); ok {
		if known && named != id && isCreditWith(q, id, name) {
			return named, true // "A, B" was once stored with the id of A
		}
		return id, true
	}
	return named, known
}

func findOrCreateArtist(q execer, name, mbid string) (int64, error) {
	if id, ok := findArtist(q, name, mbid); ok {
		if mbid != "" { // created earlier without an MBID: fill it in (the MBID must not belong to another item yet)
			_, _ = q.Exec(`UPDATE artists SET mbid=?1 WHERE id=?2 AND mbid IS NULL AND NOT EXISTS (SELECT 1 FROM artists WHERE mbid=?1)`, mbid, id)
		}
		return id, nil
	}
	r, err := q.Exec(`INSERT INTO artists(id,name,mbid) VALUES(`+nextID("artist")+`,?,?)`, name, nullStr(mbid))
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	return id, addAlias(q, "artist", id, name, "scrobble", true)
}

// FirstArtist finds the artist that the first name of a stored listen belongs to, the way a scrobble does.
// name is the name it was found by: the first part when the credit was split.
func (s *Store) FirstArtist(l Listen) (id int64, name string, ok bool) {
	names, mbids := cleanArtists(l.Artists, l.ArtistMBIDs)
	l.Artists, l.ArtistMBIDs = names, mbids
	names, mbids, _ = splitCredit(s.DB, l)
	if len(names) == 0 {
		return 0, "", false
	}
	id, ok = findArtist(s.DB, names[0], mbids[0])
	return id, names[0], ok
}

// findOrCreateAlbum: after a merge an artist can have two albums with this title; the one that has the track goes first.
func findOrCreateAlbum(q execer, title, mbid, track string, artistID int64, added *[]credit) (int64, error) {
	if mbid != "" {
		var id int64
		if q.QueryRow(`SELECT id FROM albums WHERE mbid=?`, mbid).Scan(&id) == nil {
			return id, nil
		}
	}
	var id int64
	err := q.QueryRow(`SELECT a.item_id FROM aliases a JOIN album_artists aa ON aa.album_id=a.item_id
		WHERE a.kind='album' AND a.key=? AND aa.artist_id=?
		ORDER BY EXISTS (SELECT 1 FROM tracks t JOIN aliases k ON k.kind='track' AND k.key=? AND k.item_id=t.id WHERE t.album_id=a.item_id) DESC, a.item_id LIMIT 1`, Key(title), artistID, Key(track)).Scan(&id)
	if err == nil {
		if mbid != "" {
			_, _ = q.Exec(`UPDATE albums SET mbid=? WHERE id=? AND mbid IS NULL`, mbid, id)
		}
		return id, nil
	}
	r, err := q.Exec(`INSERT INTO albums(id,title,mbid) VALUES(`+nextID("album")+`,?,?)`, title, nullStr(mbid))
	if err != nil {
		return 0, err
	}
	id, _ = r.LastInsertId()
	if err := addAlias(q, "album", id, title, "scrobble", true); err != nil {
		return 0, err
	}
	return id, addCredit(q, credit{"owner", id, artistID}, 1, added)
}

// credit is a link between an artist and a track or album; "owner" is the artist a new album was made for.
type credit struct {
	kind       string
	id, artist int64
}

// addCredit adds that link and puts it in added when it is new.
func addCredit(q execer, c credit, primary int, added *[]credit) error {
	add := `INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) VALUES(?,?,?)`
	if c.kind == "track" {
		add = `INSERT OR IGNORE INTO track_artists(track_id,artist_id,is_primary) VALUES(?,?,?)`
	}
	r, err := q.Exec(add, c.id, c.artist, primary)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		*added = append(*added, c)
	}
	return nil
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
	r, err := q.Exec(`INSERT INTO tracks(id,title,album_id,mbid,duration) VALUES(`+nextID("track")+`,?,?,?,?)`, title, albumID, nullStr(mbid), dur)
	if err != nil {
		// recording MBID already used by another album's track: keep going without it
		r, err = q.Exec(`INSERT INTO tracks(id,title,album_id,duration) VALUES(`+nextID("track")+`,?,?,?)`, title, albumID, dur)
		if err != nil {
			return 0, err
		}
	}
	id, _ = r.LastInsertId()
	return id, addAlias(q, "track", id, title, "scrobble", true)
}

// titled: track t has title ?1, or had it before it was renamed or merged (?3 is its key).
const titled = `(t.title COLLATE LGFOLD = ?1 OR EXISTS (SELECT 1 FROM aliases WHERE kind='track' AND key=?3 AND item_id=t.id))`

// hasAlbum: the artist has this album, or this track when no album was sent.
func hasAlbum(q execer, album, track string, artistID int64) (ok bool) {
	if album == "" {
		_ = q.QueryRow(`SELECT EXISTS (SELECT 1 FROM tracks t JOIN track_artists ta ON ta.track_id=t.id WHERE `+titled+` AND ta.artist_id=?2)`, track, artistID, Key(track)).Scan(&ok)
		return ok
	}
	_ = q.QueryRow(`SELECT EXISTS (SELECT 1 FROM aliases a JOIN album_artists aa ON aa.album_id=a.item_id WHERE a.kind='album' AND a.key=? AND aa.artist_id=?)`, Key(album), artistID).Scan(&ok)
	return ok
}

// hasTrack: the artist has this track, on this album when one was sent.
func hasTrack(q execer, album, track string, artistID int64) (ok bool) {
	_ = q.QueryRow(`SELECT EXISTS (SELECT 1 FROM tracks t JOIN track_artists ta ON ta.track_id=t.id WHERE `+titled+` AND ta.artist_id=?2
		AND (?4='' OR EXISTS (SELECT 1 FROM aliases WHERE kind='album' AND key=?5 AND item_id=t.album_id)))`, track, artistID, Key(track), strings.TrimSpace(album), Key(album)).Scan(&ok)
	return ok
}

// ErrInvalid is returned for scrobbles missing mandatory fields.
var ErrInvalid = errors.New("listen needs artist, track and timestamp")

// resolve finds or creates artist(s), album and track for a listen, and links them.
// bestVersion orders versions of a track t: one whose album has a cover first, then the most played, then the oldest,
// so a report without an album lands on the real album instead of a loose one named after the track.
const bestVersion = `(SELECT coalesce(image,'')='' FROM albums WHERE id=t.album_id), coalesce((SELECT plays FROM track_stats WHERE track_id=t.id),0) DESC, t.id`

func resolve(tx execer, l Listen) (int64, error) {
	var whole int64
	sent := l
	l.Artists, l.ArtistMBIDs, whole = splitCredit(tx, l)
	if whole > 0 && len(sent.Artists) == 1 && hasTrack(tx, l.Album, l.Track, whole) { // stored under "A, B" as one artist: it is that track, not a new one
		l.Artists, l.ArtistMBIDs, whole = sent.Artists, nil, 0
	}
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
	owner := ids[0]
	album := strings.TrimSpace(l.Album)
	if whole > 0 && !hasAlbum(tx, album, l.Track, owner) && hasAlbum(tx, album, l.Track, whole) {
		owner = whole // stored earlier under "A, B" as one artist: use that album instead of making a second one
	}
	if album == "" {
		// no release sent (some apps): reuse the album this track already has instead of inventing one named after it
		var known string
		if tx.QueryRow(`SELECT al.title FROM tracks t JOIN albums al ON al.id=t.album_id JOIN track_artists ta ON ta.track_id=t.id
			WHERE `+titled+` AND ta.artist_id=?2 ORDER BY t.title COLLATE LGFOLD = ?1 DESC, `+bestVersion+` LIMIT 1`, l.Track, owner, Key(l.Track)).Scan(&known) == nil {
			album = known
		} else {
			album = l.Track
		}
	}
	var added []credit
	albumID, err := findOrCreateAlbum(tx, album, l.AlbumMBID, l.Track, owner, &added)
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
		if err = addCredit(tx, credit{"track", trackID, id}, p, &added); err != nil {
			return 0, err
		}
		if err = addCredit(tx, credit{"album", albumID, id}, 0, &added); err != nil {
			return 0, err
		}
	}
	return trackID, keepCredits(tx, trackID, added)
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
	if added, trackID, err = storeListen(tx, l, window, window > 0); err != nil {
		return false, 0, err
	}
	return added, trackID, tx.Commit()
}

// storeListen adds one listen. near: one of the same track within window seconds counts as this one.
func storeListen(tx execer, l Listen, window int64, near bool) (added bool, trackID int64, err error) {
	if near { // first: a duplicate must not leave a new (empty) album or track behind
		track, ts, err := nearDuplicate(tx, l, window)
		if err != nil {
			return false, 0, err
		}
		if track > 0 {
			return false, 0, keepSecond(tx, track, ts, l, window)
		}
	}
	if trackID, err = resolve(tx, l); err != nil {
		return false, 0, err
	}
	res, err := tx.Exec(`INSERT OR IGNORE INTO listens(track_id,ts,client,duration) VALUES(?,?,?,?)`, trackID, l.TS, l.Client, nullDur(l.Duration))
	if err != nil {
		return false, 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, trackID, keepSecond(tx, trackID, l.TS, l, 0)
	}
	return true, trackID, keepHeard(tx, trackID, l)
}

func nullDur(d int) any {
	if d <= 0 {
		return nil
	}
	return d
}

// AddListensBatch stores valid non-duplicate listens inside one database transaction.
func (s *Store) AddListensBatch(listens []Listen, window int64) (added, invalid int, err error) {
	tx, err := s.beginBatch()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	// Between the oldest and the newest listen there can be a double. Outside that, as in most of a first import, nothing has to be looked up.
	var oldest, newest int64
	if err := tx.QueryRow(`SELECT coalesce(min(ts),?), coalesce(max(ts),?) FROM listens`, int64(math.MaxInt64), int64(math.MinInt64)).Scan(&oldest, &newest); err != nil {
		return 0, 0, err
	}
	for _, l := range listens {
		l.Track = strings.TrimSpace(l.Track)
		l.Artists, l.ArtistMBIDs = cleanArtists(l.Artists, l.ArtistMBIDs)
		if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 {
			invalid++
			continue
		}
		near := window
		if l.Own {
			near = 0
		}
		alone := l.TS+near < oldest || l.TS-near > newest
		ok, _, err := storeListen(tx, l, near, !alone && (window > 0 || l.Own))
		if err != nil {
			return 0, 0, err
		}
		oldest, newest = min(oldest, l.TS), max(newest, l.TS)
		if ok {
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
	if len(outN) == len(names) && len(mbids) > len(names) {
		outM = append(outM, mbids[len(names):]...) // more ids than names: splitCredit reads the count
	}
	return outN, outM
}

// nearDuplicate finds the listen closest in time of the same folded title by an existing/lead artist, within `window`
// seconds and regardless of album spelling differences. Names from before a merge or another name count as well.
// "A & B" and only "A" are the same, "A & B" and "A & C" are not. track is 0 when there is none.
func nearDuplicate(tx execer, l Listen, window int64) (track, ts int64, err error) {
	rows, err := tx.Query(`SELECT x.track_id, x.ts, t.title, a.name, a.id, EXISTS (SELECT 1 FROM aliases WHERE kind='track' AND key=?3 AND item_id=t.id) FROM listens x JOIN tracks t ON t.id=x.track_id
		JOIN track_artists ta ON ta.track_id=t.id JOIN artists a ON a.id=ta.artist_id WHERE x.ts BETWEEN ?1 AND ?2
		ORDER BY abs(x.ts-?4), x.ts, x.track_id`, l.TS-window, l.TS+window, Key(l.Track), l.TS)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	wantTitle := textnorm.Fold(l.Track)
	type found struct {
		track, ts int64
		names     []string
		artists   []int64
	}
	var by []found // the ones with this title
	for rows.Next() {
		var title, name string
		var track, ts, artist int64
		var known bool
		if err := rows.Scan(&track, &ts, &title, &name, &artist, &known); err != nil {
			return 0, 0, err
		}
		if !known && textnorm.Fold(title) != wantTitle {
			continue
		}
		if n := len(by); n == 0 || by[n-1].track != track || by[n-1].ts != ts {
			by = append(by, found{track: track, ts: ts})
		}
		f := &by[len(by)-1]
		f.names, f.artists = append(f.names, name), append(f.artists, artist)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(by) == 0 {
		return 0, 0, err
	}
	ids := make([]int64, len(l.Artists))
	for i, a := range l.Artists {
		ids[i], _ = findAlias(tx, "artist", a)
	}
	byAlias := -1
	for i, f := range by {
		if otherGuests(tx, l.Artists, f.names, f.artists) {
			continue
		}
		for _, name := range f.names {
			gotFull, gotLead := textnorm.Fold(name), textnorm.Fold(textnorm.LeadArtist(name))
			for _, a := range l.Artists {
				if gotFull == textnorm.Fold(a) || (gotLead != "" && gotLead == textnorm.Fold(textnorm.LeadArtist(a))) {
					return f.track, f.ts, nil
				}
			}
		}
		if byAlias < 0 && slices.ContainsFunc(ids, func(id int64) bool { return id > 0 && slices.Contains(f.artists, id) }) {
			byAlias = i
		}
	}
	if byAlias >= 0 {
		return by[byAlias].track, by[byAlias].ts, nil
	}
	return 0, 0, nil
}

// otherGuests: both credits name someone the other one does not, and share one artist at most: "A & B" and "A & C".
func otherGuests(tx execer, sent, stored []string, artists []int64) bool {
	parts := func(names []string) map[string]string {
		out := map[string]string{}
		for _, n := range names {
			for _, p := range textnorm.CreditParts(n) {
				if k := artistKey(p); k != "" {
					out[k] = p
				}
			}
		}
		return out
	}
	a, b := parts(sent), parts(stored)
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	shared := 0
	for k, name := range a {
		if _, same := b[k]; same {
			shared++
		} else if id, ok := findAlias(tx, "artist", name); ok && slices.Contains(artists, id) { // another name of the same artist
			shared++
		}
	}
	return shared < 2
}

// PlayKey is the key PlaysBetween counts by: the title and the lead artist, without case or accents.
func PlayKey(artist, track string) string {
	return textnorm.Fold(strings.TrimSpace(textnorm.LeadArtist(artist))) + "\x00" + textnorm.Fold(strings.TrimSpace(track))
}

// PlayKeysNow gives the keys of the tracks that were once known by these names, before a merge or another name.
func (s *Store) PlayKeysNow(artist, track string) ([]string, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT a.name, t.title FROM aliases k JOIN tracks t ON t.id=k.item_id JOIN track_artists x ON x.track_id=t.id JOIN artists a ON a.id=x.artist_id
		WHERE k.kind='track' AND k.key=?1 AND EXISTS (SELECT 1 FROM aliases WHERE kind='artist' AND key=?2 AND item_id=a.id) LIMIT 50`, Key(track), Key(artist))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name, title string
		if err := rows.Scan(&name, &title); err != nil {
			return nil, err
		}
		out = append(out, PlayKey(name, title))
	}
	return out, rows.Err()
}

// PlaysBetween gives the times of the listens per PlayKey from `from` up to `to`, in order. A listen is there once for
// each of its artists.
func (s *Store) PlaysBetween(from, to int64) (map[string][]int64, error) {
	rows, err := s.DB.Query(`SELECT x.ts, t.title, a.name FROM listens x JOIN tracks t ON t.id=x.track_id
		JOIN track_artists ta ON ta.track_id=t.id JOIN artists a ON a.id=ta.artist_id WHERE x.ts>=? AND x.ts<? ORDER BY x.ts`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]int64{}
	for rows.Next() {
		var ts int64
		var title, name string
		if err := rows.Scan(&ts, &title, &name); err != nil {
			return nil, err
		}
		k := PlayKey(name, title)
		out[k] = append(out[k], ts)
	}
	return out, rows.Err()
}

// HeardToo counts the listens that do not count now, but come back when a merge is undone.
func (s *Store) HeardToo() (n int, err error) {
	err = s.DB.QueryRow(`SELECT count(*) FROM heard_too`).Scan(&n)
	return n, err
}
