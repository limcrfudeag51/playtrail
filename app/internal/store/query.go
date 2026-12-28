package store

import (
	"database/sql"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Item is a row in any ranked or listed view (artist, album or track).
type Item struct {
	Rank     int    `json:"rank,omitempty"`
	Shift    *int   `json:"shift,omitempty"`
	NewEntry bool   `json:"newEntry,omitempty"`
	Up       int    `json:"up,omitempty"` // climbers: how many more plays than in the other period
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Sub      string `json:"sub,omitempty"` // artist name(s) for albums/tracks
	Ar       []Ref  `json:"ar,omitempty"`  // the same artists with their ids, so the names can link
	Image    string `json:"image,omitempty"`
	AlbumID  int64  `json:"albumId,omitempty"`
	Count    int    `json:"count"`
	Last     int64  `json:"last,omitempty"`
	Dur      int    `json:"dur,omitempty"`
	N        int    `json:"n,omitempty"`
}

// Play is one listen in the history.
type Play struct {
	TS      int64  `json:"ts"`
	Client  string `json:"client"`
	TrackID int64  `json:"trackId"`
	Title   string `json:"title"`
	Sub     string `json:"sub"`
	Ar      []Ref  `json:"ar,omitempty"`
	AlbumID int64  `json:"albumId"`
	Image   string `json:"image,omitempty"`
	Length  int    `json:"length,omitempty"` // seconds, only from Now
}

const artistNames = `(SELECT group_concat(name, ', ') FROM (SELECT a.name FROM track_artists ta JOIN artists a ON a.id=ta.artist_id WHERE ta.track_id=t.id ORDER BY ta.is_primary DESC, a.id))`
const albumArtistNames = `(SELECT group_concat(name, ', ') FROM (SELECT a.name FROM album_artists aa JOIN artists a ON a.id=aa.artist_id WHERE aa.album_id=al.id ORDER BY aa.is_primary DESC, a.id))`

// artistRefs and albumArtistRefs are the same lists as id\x1fname pairs split by \x1e; splitRefs reads them back.
const artistRefs = `(SELECT group_concat(r, char(30)) FROM (SELECT a.id||char(31)||a.name r FROM track_artists ta JOIN artists a ON a.id=ta.artist_id WHERE ta.track_id=t.id ORDER BY ta.is_primary DESC, a.id))`
const albumArtistRefs = `(SELECT group_concat(r, char(30)) FROM (SELECT a.id||char(31)||a.name r FROM album_artists aa JOIN artists a ON a.id=aa.artist_id WHERE aa.album_id=al.id ORDER BY aa.is_primary DESC, a.id))`

// Ref is an artist named under an album, track or listen.
type Ref struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// splitRefs turns an artistRefs value into the display names and the refs; plain text (an old now-playing report) stays as it is.
func splitRefs(v string) (string, []Ref) {
	if !strings.Contains(v, "\x1f") {
		return v, nil
	}
	parts := strings.Split(v, "\x1e")
	refs := make([]Ref, 0, len(parts))
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		id, name, _ := strings.Cut(p, "\x1f")
		n, _ := strconv.ParseInt(id, 10, 64)
		refs = append(refs, Ref{n, name})
		names = append(names, name)
	}
	return strings.Join(names, ", "), refs
}

func scanItems(rows *sql.Rows, err error, kind string) ([]Item, error) {
	return scanItemRows(rows, err, kind, false)
}

func scanItemRows(rows *sql.Rows, err error, kind string, ranked bool) ([]Item, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var sub, img sql.NullString
		var alb sql.NullInt64
		fields := []any{&it.ID, &it.Title, &sub, &img, &alb, &it.Count, &it.Last}
		if ranked {
			fields = append(fields, &it.Rank)
		}
		if err := rows.Scan(fields...); err != nil {
			return nil, err
		}
		it.Image, it.AlbumID = img.String, alb.Int64
		it.Sub, it.Ar = splitRefs(sub.String)
		if kind == "album" {
			it.AlbumID = it.ID
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Top ranks artists, albums or tracks by listens since `since` (unix seconds, 0 = all time).
func (s *Store) Top(kind string, since int64, limit int, artistID int64) ([]Item, error) {
	return s.TopBetween(kind, since, 1<<62, limit, artistID)
}

// TopBetween is Top for the window [since, until).
func (s *Store) TopBetween(kind string, since, until int64, limit int, artistID int64) ([]Item, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	// all time: the totals per track are kept already, so not every listen has to be read
	from, window := `count(*) c,max(l.ts) FROM listens l`, []any{since, until}
	where := `WHERE l.ts>=? AND l.ts<? `
	if since <= 0 && until >= 1<<62 {
		from, window, where = `sum(l.plays) c,max(l.last_ts) FROM track_stats l`, nil, `WHERE 1 `
	}
	switch kind {
	case "artist":
		return s.items("artist", `SELECT a.id,a.name,NULL,a.image,NULL,`+from+`
			JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id
			`+where+`GROUP BY a.id ORDER BY c DESC,a.name,a.id LIMIT ?`, append(window, limit)...)
	case "album":
		return s.items("album", `SELECT al.id,al.title,`+albumArtistRefs+`,al.image,NULL,`+from+`
			JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id
			`+where+`GROUP BY al.id ORDER BY c DESC,al.title,al.id LIMIT ?`, append(window, limit)...)
	case "track":
		q := `SELECT t.id,t.title,` + artistRefs + `,al.image,al.id,` + from + `
			JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id
			` + where + map[bool]string{true: `AND t.id IN (SELECT track_id FROM track_artists WHERE artist_id=?) `, false: ``}[artistID > 0] +
			`GROUP BY t.id ORDER BY c DESC,t.title,t.id LIMIT ?`
		if artistID > 0 {
			return s.items("track", q, append(window, artistID, limit)...)
		}
		return s.items("track", q, append(window, limit)...)
	}
	return nil, sql.ErrNoRows
}

func (s *Store) items(kind, q string, args ...any) ([]Item, error) {
	rows, err := s.DB.Query(q, args...)
	return scanItems(rows, err, kind)
}

// Recent returns listens newest first, optionally continuing after cursor (ts,trackID).
func (s *Store) Recent(limit int, beforeTS, beforeTrack int64) ([]Play, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if beforeTS == 0 {
		beforeTS = 1 << 62
	}
	rows, err := s.DB.Query(`SELECT l.ts,l.client,t.id,t.title,`+artistRefs+`,al.id,al.image FROM listens l
		JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id
		WHERE (l.ts,l.track_id) < (?,?) ORDER BY l.ts DESC, l.track_id DESC LIMIT ?`, beforeTS, beforeTrack, limit)
	return scanPlays(rows, err)
}

// FindListens is Recent for one track, or (track 0) for the songs whose title, artist or album matches q.
// total counts every listen that matches, not only the ones returned.
func (s *Store) FindListens(q string, track int64, limit int, beforeTS, beforeTrack int64) (plays []Play, total int, err error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if beforeTS == 0 {
		beforeTS = 1 << 62
	}
	found, arg := `SELECT ?1`, any(track)
	if track == 0 {
		q = typed(q)
		arg = q
		found = `SELECT item_id FROM aliases WHERE kind='track' AND lgmatch(key,?1)<9
			UNION SELECT track_id FROM track_artists WHERE artist_id IN (SELECT item_id FROM aliases WHERE kind='artist' AND lgmatch(key,?1)<9)
			UNION SELECT id FROM tracks WHERE album_id IN (SELECT item_id FROM aliases WHERE kind='album' AND lgmatch(key,?1) IN (0,1,2,4))` // not 3, in the middle of a word: the list does not show the album
		if strings.Contains(q, " ") {
			found += ` UNION SELECT t.id FROM artists a JOIN track_artists ta ON ta.artist_id=a.id JOIN tracks t ON t.id=ta.track_id
				WHERE lgany(a.name,?1) AND lgmatch(a.name||' '||t.title,?1)<9`
		}
	}
	with := `WITH found(id) AS MATERIALIZED (` + found + `) `
	if err = s.DB.QueryRow(with+`SELECT coalesce(sum(plays),0) FROM track_stats WHERE track_id IN (SELECT id FROM found)`, arg).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.Query(with+`SELECT l.ts,l.client,t.id,t.title,`+artistRefs+`,al.id,al.image FROM (
		SELECT * FROM listens WHERE track_id IN (SELECT id FROM found) AND (ts,track_id) < (?2,?3) ORDER BY ts DESC, track_id DESC LIMIT ?4) l
		JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id ORDER BY l.ts DESC, l.track_id DESC`, arg, beforeTS, beforeTrack, limit)
	plays, err = scanPlays(rows, err)
	return plays, total, err
}

// scanPlays reads the rows of a plays query (ts, client, track id, title, artists, album id, image).
func scanPlays(rows *sql.Rows, err error) ([]Play, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Play{}
	for rows.Next() {
		var p Play
		var sub, img sql.NullString
		if err := rows.Scan(&p.TS, &p.Client, &p.TrackID, &p.Title, &sub, &p.AlbumID, &img); err != nil {
			return nil, err
		}
		p.Image = img.String
		p.Sub, p.Ar = splitRefs(sub.String)
		out = append(out, p)
	}
	return out, rows.Err()
}

// Count returns the number of listens since `since`.
func (s *Store) Count(since int64) (n int, err error) {
	err = s.DB.QueryRow(`SELECT count(*) FROM listens WHERE ts>=?`, since).Scan(&n)
	return
}

// Counts are the library totals shown on the dashboard.
func (s *Store) Counts() (listens, artists, albums, tracks int, err error) {
	err = s.DB.QueryRow(`SELECT (SELECT count(*) FROM listens),(SELECT count(*) FROM artists),(SELECT count(*) FROM albums),(SELECT count(*) FROM tracks)`).Scan(&listens, &artists, &albums, &tracks)
	return
}

// Timestamps lists listen times in [from,to) for one scope (artist/album, or 0 for everything).
func (s *Store) Timestamps(from, to int64, artistID, albumID int64) ([]int64, error) {
	q := `SELECT l.ts FROM listens l WHERE l.ts>=? AND l.ts<?`
	args := []any{from, to}
	if artistID > 0 {
		q += ` AND l.track_id IN (SELECT track_id FROM track_artists WHERE artist_id=?)`
		args = append(args, artistID)
	}
	if albumID > 0 {
		q += ` AND l.track_id IN (SELECT id FROM tracks WHERE album_id=?)`
		args = append(args, albumID)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, rows.Err()
}

// Artist is the detail view of an artist.
type Artist struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image,omitempty"`
	Plays   int    `json:"plays"`
	First   int64  `json:"first"`
	Last    int64  `json:"last"`
	Seconds int64  `json:"seconds"`
	Albums  []Item `json:"albums"`
	Tracks  []Item `json:"tracks"`
}

func (s *Store) GetArtist(id int64) (*Artist, error) {
	a := &Artist{ID: id}
	var img sql.NullString
	if err := s.DB.QueryRow(`SELECT name,image FROM artists WHERE id=?`, id).Scan(&a.Name, &img); err != nil {
		return nil, err
	}
	a.Image = img.String
	s.DB.QueryRow(`SELECT count(*),coalesce(min(l.ts),0),coalesce(max(l.ts),0) FROM listens l
		WHERE l.track_id IN (SELECT track_id FROM track_artists WHERE artist_id=?)`, id).Scan(&a.Plays, &a.First, &a.Last)
	a.Seconds, _ = s.Seconds(0, 0, id, 0)
	var err error
	if a.Tracks, err = s.Top("track", 0, 10, id); err != nil {
		return nil, err
	}
	a.Albums, err = s.items("album", `SELECT al.id,al.title,`+albumArtistRefs+`,al.image,NULL,
		(SELECT count(*) FROM listens l JOIN tracks t ON t.id=l.track_id WHERE t.album_id=al.id),
		(SELECT coalesce(max(l.ts),0) FROM listens l JOIN tracks t ON t.id=l.track_id WHERE t.album_id=al.id)
		FROM albums al JOIN album_artists x ON x.album_id=al.id WHERE x.artist_id=? ORDER BY 6 DESC`, id)
	return a, err
}

// Album is the detail view of an album.
type Album struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Image   string `json:"image,omitempty"`
	Artists []Item `json:"artists"`
	Plays   int    `json:"plays"`
	Seconds int64  `json:"seconds"`
	Last    int64  `json:"last"`
	Tracks  []Item `json:"tracks"`
}

func (s *Store) GetAlbum(id int64) (*Album, error) {
	al := &Album{ID: id}
	var img sql.NullString
	if err := s.DB.QueryRow(`SELECT title,image FROM albums WHERE id=?`, id).Scan(&al.Title, &img); err != nil {
		return nil, err
	}
	al.Image = img.String
	al.Artists = []Item{}
	if rows, err := s.DB.Query(`SELECT a.id,a.name FROM album_artists x JOIN artists a ON a.id=x.artist_id WHERE x.album_id=? ORDER BY x.is_primary DESC,a.id`, id); err == nil {
		for rows.Next() {
			var it Item
			if rows.Scan(&it.ID, &it.Title) == nil {
				al.Artists = append(al.Artists, it)
			}
		}
		rows.Close()
	}
	s.DB.QueryRow(`SELECT count(*),coalesce(max(l.ts),0) FROM listens l JOIN tracks t ON t.id=l.track_id WHERE t.album_id=?`, id).Scan(&al.Plays, &al.Last)
	al.Seconds, _ = s.Seconds(0, 0, 0, id)
	rows, err := s.DB.Query(`SELECT t.id,t.title,t.duration,coalesce(st.plays,0),
		(SELECT coalesce(max(ts),0) FROM listens WHERE track_id=t.id) FROM tracks t LEFT JOIN track_stats st ON st.track_id=t.id
		WHERE t.album_id=? ORDER BY t.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	al.Tracks = []Item{}
	for n := 1; rows.Next(); n++ {
		it := Item{N: n}
		if err := rows.Scan(&it.ID, &it.Title, &it.Dur, &it.Count, &it.Last); err != nil {
			return nil, err
		}
		al.Tracks = append(al.Tracks, it)
	}
	return al, rows.Err()
}

// sortOrders maps a sort key to an ORDER BY over the columns c (plays), lt (last listen) and id.
// "least" and "oldest" only look at things that were played at least once.
var sortOrders = map[string][2]string{
	"plays":  {"", "c DESC,title"},
	"least":  {"WHERE c>0", "c ASC,title"},
	"recent": {"WHERE c>0", "lt DESC,title"},
	"oldest": {"WHERE c>0", "lt ASC,title"},
	"new":    {"", "id DESC"},
	"az":     {"", "title COLLATE LGFOLD,id"},
}

// ListSorted lists artists, albums or tracks, filtered by name and ordered by `sort` (see sortOrders).
func (s *Store) ListSorted(kind, q, sort string, limit, offset int) ([]Item, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	if offset < 0 {
		offset = 0
	}
	ord, ok := sortOrders[sort]
	if !ok {
		ord = sortOrders["plays"]
	}
	q = typed(q)
	var inner string
	switch kind {
	case "artist":
		inner = `SELECT a.id id,a.name title,NULL sub,a.image img,NULL alb,
			(SELECT coalesce(sum(ts.plays),0) FROM track_artists ta JOIN track_stats ts ON ts.track_id=ta.track_id WHERE ta.artist_id=a.id) c,
			(SELECT coalesce(max(ts.last_ts),0) FROM track_artists ta JOIN track_stats ts ON ts.track_id=ta.track_id WHERE ta.artist_id=a.id) lt
			FROM artists a WHERE (?='' OR a.id IN (SELECT item_id FROM aliases WHERE kind='artist' AND lgmatch(key,?)<9))`
	case "track":
		inner = `SELECT t.id id,t.title title,` + artistRefs + ` sub,al.image img,al.id alb,coalesce(ts.plays,0) c,coalesce(ts.last_ts,0) lt
			FROM tracks t JOIN albums al ON al.id=t.album_id LEFT JOIN track_stats ts ON ts.track_id=t.id
			WHERE (?='' OR t.id IN (SELECT item_id FROM aliases WHERE kind='track' AND lgmatch(key,?)<9))`
	default:
		kind = "album"
		inner = `SELECT al.id id,al.title title,` + albumArtistRefs + ` sub,al.image img,NULL alb,
			(SELECT coalesce(sum(plays),0) FROM track_stats WHERE track_id IN (SELECT id FROM tracks WHERE album_id=al.id)) c,
			(SELECT coalesce(max(last_ts),0) FROM track_stats WHERE track_id IN (SELECT id FROM tracks WHERE album_id=al.id)) lt
			FROM albums al WHERE (?='' OR al.id IN (SELECT item_id FROM aliases WHERE kind='album' AND lgmatch(key,?)<9))`
	}
	return s.items(kind, `SELECT id,title,sub,img,alb,c,lt FROM (`+inner+`) `+ord[0]+` ORDER BY `+ord[1]+` LIMIT ? OFFSET ?`, q, q, limit, offset)
}

// SearchHit is a grouped search result.
type SearchHit struct {
	Kind string `json:"kind"`
	Item
}

// Search matches names/aliases across artists, albums and tracks the way people type them (textnorm.Match). Better
// matches come first, then play count. An album or track is also found by its artist and title together ("kid cudi day").
// The match step is cheap and only the best few candidates get their play counts looked up; the three kinds run side by side.
func (s *Store) Search(q string, per int) ([]SearchHit, error) {
	if per <= 0 || per > 50 {
		per = 10
	}
	q = typed(q)
	if q == "" {
		return []SearchHit{}, nil
	}
	// m picks the best-matching ids from the alias table; the select list below runs for those few only.
	// ?1 is what was typed, ?2 how many are shown.
	match := func(kind, withArtist string) string {
		names := `SELECT item_id id, min(lgmatch(key,?1)) r, length(min(key)) l FROM aliases WHERE kind='` + kind + `' AND lgmatch(key,?1)<9 GROUP BY item_id`
		if withArtist != "" && strings.Contains(q, " ") {
			names = `SELECT id, min(r) r, min(l) l FROM (` + names + ` UNION ALL ` + withArtist + `) GROUP BY id`
		}
		return `(SELECT id,r FROM (` + names + `) ORDER BY r,l LIMIT 80) m`
	}
	// Artists that have some of the typed words; one that has them all is found by itself, without everything it made.
	const some = `(SELECT id,name FROM artists WHERE lgany(name,?1) AND lgmatch(name,?1)=9) a`
	jobs := []struct{ kind, sql string }{
		{"artist", `SELECT a.id,a.name,NULL,a.image,NULL,
			(SELECT coalesce(sum(ts.plays),0) FROM track_artists ta JOIN track_stats ts ON ts.track_id=ta.track_id WHERE ta.artist_id=a.id) c,0
			FROM ` + match("artist", "") + ` JOIN artists a ON a.id=m.id ORDER BY m.r,c DESC,a.name COLLATE LGFOLD LIMIT ?2`},
		{"album", `SELECT al.id,al.title,` + albumArtistRefs + `,al.image,NULL,
			(SELECT coalesce(sum(ts.plays),0) FROM tracks t JOIN track_stats ts ON ts.track_id=t.id WHERE t.album_id=al.id) c,0
			FROM ` + match("album", `SELECT x.id,5,0 FROM `+some+` JOIN album_artists aa ON aa.artist_id=a.id JOIN albums x ON x.id=aa.album_id
				WHERE lgmatch(a.name||' '||x.title,?1)<9`) + ` JOIN albums al ON al.id=m.id ORDER BY m.r,c DESC,al.title COLLATE LGFOLD LIMIT ?2`},
		{"track", `SELECT t.id,t.title,` + artistRefs + `,al.image,al.id,coalesce(ts.plays,0) c,0
			FROM ` + match("track", `SELECT x.id,5,-coalesce(xs.plays,0) FROM `+some+` JOIN track_artists ta ON ta.artist_id=a.id JOIN tracks x ON x.id=ta.track_id
				LEFT JOIN track_stats xs ON xs.track_id=x.id WHERE lgmatch(a.name||' '||x.title,?1)<9`) + `
			JOIN tracks t ON t.id=m.id JOIN albums al ON al.id=t.album_id LEFT JOIN track_stats ts ON ts.track_id=t.id
			ORDER BY m.r,c DESC,t.title COLLATE LGFOLD LIMIT ?2`},
	}
	res := make([][]Item, len(jobs))
	errs := make([]error, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, err := s.DB.Query(j.sql, q, per)
			res[i], errs[i] = scanItems(rows, err, j.kind)
		}()
	}
	wg.Wait()
	out := []SearchHit{}
	for i, j := range jobs {
		if errs[i] != nil {
			return nil, errs[i]
		}
		for _, it := range res[i] {
			out = append(out, SearchHit{Kind: j.kind, Item: it})
		}
	}
	return out, nil
}

// Now returns the last "now playing" report that has not expired.
func (s *Store) Now() (*Play, error) {
	var p Play
	var trackID sql.NullInt64
	var title, sub, img, client sql.NullString
	err := s.DB.QueryRow(`SELECT p.started,coalesce(p.client,''),t.id,coalesce(t.title,p.title),
		coalesce(`+artistRefs+`,p.sub),coalesce(al.id,p.album_id),coalesce(al.image,p.image),coalesce(t.duration,0)
		FROM playing p LEFT JOIN tracks t ON t.id=p.track_id LEFT JOIN albums al ON al.id=t.album_id
		WHERE p.id=1 AND p.expires>?`, time.Now().Unix()).
		Scan(&p.TS, &client, &trackID, &title, &sub, &p.AlbumID, &img, &p.Length)
	if err != nil {
		return nil, nil
	}
	if strings.TrimSpace(title.String) == "" {
		return nil, nil
	}
	p.Client = client.String
	p.TrackID = trackID.Int64
	p.Title = title.String
	p.Sub, p.Ar = splitRefs(sub.String)
	p.Image = img.String
	return &p, nil
}

// SetNowPlay records a now-playing report without requiring a catalog row when trackID <= 0.
func (s *Store) SetNowPlay(trackID, albumID int64, title, sub, img, client string, ttl int) error {
	var tid any
	if trackID > 0 {
		tid = trackID
	}
	now := time.Now().Unix()
	_, err := s.DB.Exec(`INSERT INTO playing(id,track_id,title,sub,album_id,image,client,started,expires) VALUES(1,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET track_id=excluded.track_id,title=excluded.title,sub=excluded.sub,album_id=excluded.album_id,image=excluded.image,client=excluded.client,started=excluded.started,expires=excluded.expires`,
		tid, title, sub, albumID, img, client, now, now+int64(ttl))
	return err
}

// KeepNow corrects when the playing track began and keeps it up for ttl more seconds.
func (s *Store) KeepNow(started int64, ttl int) error {
	_, err := s.DB.Exec(`UPDATE playing SET started=?,expires=? WHERE id=1`, started, time.Now().Unix()+int64(ttl))
	return err
}

// ClearNow ends what plays when client reported it.
func (s *Store) ClearNow(client string) error {
	_, err := s.DB.Exec(`DELETE FROM playing WHERE client=?`, client)
	return err
}

// Length is how long a track is in seconds, 0 when unknown.
func (s *Store) Length(trackID int64) (sec int) {
	_ = s.DB.QueryRow(`SELECT duration FROM tracks WHERE id=?`, trackID).Scan(&sec)
	return sec
}

// SetLength fills in the length of a track that has none yet.
func (s *Store) SetLength(trackID int64, sec int) error {
	_, err := s.DB.Exec(`UPDATE tracks SET duration=? WHERE id=? AND duration=0`, sec, trackID)
	return err
}

// ListenRow is one listen with the names needed to answer ListenBrainz "get listens" requests.
type ListenRow struct {
	TS                   int64
	Track, Artist, Album string
}

// Listens returns up to count listens with minTS < ts < maxTS (0 = no bound), newest first.
// With only a lower bound it returns the oldest listens after it, as ListenBrainz does.
func (s *Store) Listens(minTS, maxTS int64, count int) ([]ListenRow, error) {
	if count <= 0 || count > 1000 {
		count = 25
	}
	if maxTS == 0 {
		maxTS = 1 << 62
	}
	order := "DESC"
	if minTS > 0 && maxTS == 1<<62 {
		order = "ASC"
	}
	rows, err := s.DB.Query(`SELECT l.ts,t.title,`+artistNames+`,al.title FROM listens l
		JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id
		WHERE l.ts>? AND l.ts<? ORDER BY l.ts `+order+`, l.track_id `+order+` LIMIT ?`, minTS, maxTS, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ListenRow{}
	for rows.Next() {
		var r ListenRow
		var artist, album sql.NullString
		if err := rows.Scan(&r.TS, &r.Track, &artist, &album); err != nil {
			return nil, err
		}
		r.Artist, r.Album = artist.String, album.String
		out = append(out, r)
	}
	if order == "ASC" { // newest first in the answer either way
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, rows.Err()
}

// AppCount is one app in the history and how many listens came from it.
type AppCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Clients lists the apps listens came from, most used first; listens without an app are left out.
func (s *Store) Clients() ([]AppCount, error) {
	rows, err := s.DB.Query(`SELECT client, count(*) n FROM listens WHERE client!='' GROUP BY client ORDER BY n DESC, client LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppCount{}
	for rows.Next() {
		var a AppCount
		if err := rows.Scan(&a.Name, &a.Count); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
