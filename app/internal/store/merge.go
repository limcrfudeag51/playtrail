package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Every merge is written down in `merges`: the rows that go away, what the kept side looked like, and which listens
// moved. Undoing puts exactly those back. Listens that come in afterwards are kept in heard_as with the names they
// were sent with, so undoing can sort those too; heard_too has the ones that did not count because the merged item was
// already played at that moment. merge_items holds what a merge touched: a later merge of the same
// things has to be undone first, and ids in it are never given to something new.

// MergeOptions are the choices someone has when merging.
type MergeOptions struct {
	Picture bool // use the picture of the one that goes away
	Albums  bool // artists: also merge the albums both have
}

// mergeTables: the table of each kind and what to say when an item is missing.
var mergeTables = map[string]struct{ table, name, same, missing string }{
	"artist": {"artists", "name", "choose another artist", "artist not found"},
	"album":  {"albums", "title", "choose another album", "album not found"},
	"track":  {"tracks", "title", "choose another track", "track not found, or not on the same album"},
}

// rowCols are the columns that are written down, per table. They are named here, never taken from the stored record.
var rowCols = map[string]string{
	"artists":       "id,name,mbid,image,koito_id",
	"albums":        "id,title,mbid,image,various,koito_id",
	"tracks":        "id,title,album_id,mbid,duration,koito_id",
	"track_artists": "track_id,artist_id,is_primary",
	"album_artists": "album_id,artist_id,is_primary",
	"aliases":       "kind,item_id,alias,key,source,is_primary",
	"links":         "kind,item_id,spotify,tidal,apple_music",
	"settings":      "k,v",
	"album_years":   "album_id,year",
	"listens":       "track_id,ts,client,duration",
	"heard_as":      "track_id,ts,sent",
	"heard_too":     "track_id,ts,name,at,near,client,sent",
	"artist_genres": "artist_id,key,name,weight",
	"genre_tries":   "artist_id,name,at",
}

type tableRows map[string][][]any

// mergeRecord is what undoing needs. Gone: rows of the side that went away. Kept: how the other side was before.
type mergeRecord struct {
	Kind     string
	From     int64
	Into     int64
	Gone     tableRows
	Kept     tableRows
	Image    string        `json:",omitempty"` // the picture the merge gave the kept side
	Clash    []int64       `json:",omitempty"` // listens both had at the same second
	Unplayed bool          `json:",omitempty"` // a kept track that had no listens of its own
	Deleted  []int64       `json:",omitempty"` // of Clash: deleted since, so they do not come back
	Moved    []int64       `json:",omitempty"` // tracks that went to the kept album as they were
	Tracks   []mergeRecord `json:",omitempty"` // tracks that were merged along with their album
}

func (t tableRows) read(tx *sql.Tx, table, where string, args ...any) error {
	rows, err := tx.Query(`SELECT `+rowCols[table]+` FROM `+table+` WHERE `+where, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	n := strings.Count(rowCols[table], ",") + 1
	for rows.Next() {
		row, ptr := make([]any, n), make([]any, n)
		for i := range row {
			ptr[i] = &row[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			return err
		}
		for i, v := range row {
			if b, ok := v.([]byte); ok {
				row[i] = string(b)
			}
		}
		t[table] = append(t[table], row)
	}
	return rows.Err()
}

func putRow(tx execer, table string, row []any) error {
	n := strings.Count(rowCols[table], ",") + 1
	if len(row) != n {
		return errors.New("merge record: wrong number of columns in " + table)
	}
	_, err := tx.Exec(`INSERT OR IGNORE INTO `+table+`(`+rowCols[table]+`) VALUES(?`+strings.Repeat(",?", n-1)+`)`, row...)
	return err
}

func (t tableRows) num(table string, row, col int) int64 {
	if row < len(t[table]) && col < len(t[table][row]) {
		n, _ := t[table][row][col].(int64)
		return n
	}
	return 0
}

func (t tableRows) text(table string, row, col int) string {
	if row < len(t[table]) && col < len(t[table][row]) {
		s, _ := t[table][row][col].(string)
		return s
	}
	return ""
}

func readRecord(raw string) (r mergeRecord, err error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err = dec.Decode(&r); err == nil {
		err = r.ints()
	}
	if err != nil {
		err = fmt.Errorf("merge record: %w", err)
	}
	return r, err
}

// forget is for a listen of a track that someone deletes: of two at the very same second a merge kept one, and
// undoing must not bring the other one back.
func forget(tx *sql.Tx, track, ts int64) error {
	var any bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges WHERE data LIKE '%"Clash":%')`).Scan(&any); err != nil || !any {
		return err
	}
	type stored struct {
		id  int64
		raw string
	}
	rows, err := tx.Query(`SELECT id,data FROM merges WHERE kind!='artist' AND grp IN (SELECT merge_id FROM merge_items WHERE kind='track' AND item_id=? AND kept=1)`, track)
	if err != nil {
		return err
	}
	defer rows.Close()
	var all []stored
	for rows.Next() {
		var s stored
		if err := rows.Scan(&s.id, &s.raw); err != nil {
			return err
		}
		all = append(all, s)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, s := range all {
		r, err := readRecord(s.raw)
		if err != nil {
			return err
		}
		tracks, changed := []*mergeRecord{&r}, false
		if r.Kind == "album" {
			tracks = nil
			for i := range r.Tracks {
				tracks = append(tracks, &r.Tracks[i])
			}
		}
		for _, t := range tracks {
			had := false
			for i := range t.Gone["listens"] {
				had = had || t.Gone.num("listens", i, 1) == ts
			}
			if t.Into != track || !had || slices.Contains(t.Deleted, ts) {
				continue
			}
			if slices.Contains(t.Clash, ts) {
				t.Deleted, changed = append(t.Deleted, ts), true
			}
			if err := forget(tx, t.From, ts); err != nil { // something can have been merged into that one before
				return err
			}
		}
		if !changed {
			continue
		}
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE merges SET data=? WHERE id=?`, string(data), s.id); err != nil {
			return err
		}
	}
	return nil
}

// ints turns the numbers of a decoded record back into int64.
func (r *mergeRecord) ints() error {
	for _, t := range []tableRows{r.Gone, r.Kept} {
		for _, rows := range t {
			for _, row := range rows {
				for i, v := range row {
					if n, ok := v.(json.Number); ok {
						x, err := n.Int64()
						if err != nil {
							return err
						}
						row[i] = x
					}
				}
			}
		}
	}
	for i := range r.Tracks {
		if err := r.Tracks[i].ints(); err != nil {
			return err
		}
	}
	return nil
}

func execAll(tx execer, args []any, qs ...string) error {
	for _, q := range qs {
		if _, err := tx.Exec(q, args...); err != nil {
			return err
		}
	}
	return nil
}

// nextID is the SQL for the id of a new row. SQLite gives the id of a deleted last row out again; one that a merge
// can still bring back must stay free.
func nextID(kind string) string {
	split := ""
	if kind == "artist" { // one that was split can still be named in a merge
		split = `, coalesce((SELECT max(item_id) FROM later_credits WHERE kind IN ('split','split first')),0)`
	}
	return `(SELECT max(coalesce((SELECT max(id) FROM ` + kind + `s),0), coalesce((SELECT max(item_id) FROM merge_items WHERE kind='` + kind + `'),0)` + split + `)+1)`
}

// Merge moves everything of `from` to `into` and removes `from`. Later scrobbles with the old name end up at `into`
// too. The id it returns is for UndoMerge.
func (s *Store) Merge(kind string, from, into int64, o MergeOptions) (int64, error) {
	k, ok := mergeTables[kind]
	if !ok {
		return 0, UserError("This is not possible")
	}
	if from == into {
		return 0, UserError(k.same)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := mergeOne(tx, 0, kind, from, into, o.Picture, func() ([]SharedAlbum, error) {
		if kind != "artist" || !o.Albums {
			return nil, nil
		}
		return sharedAlbums(tx, from, into)
	})
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) MergeArtists(from, into int64) error {
	_, err := s.Merge("artist", from, into, MergeOptions{})
	return err
}

// MergeAlbums combines tracks with the same title, with their listens.
func (s *Store) MergeAlbums(from, into int64) error {
	_, err := s.Merge("album", from, into, MergeOptions{})
	return err
}

// MergeTracks is for two tracks on the same album.
func (s *Store) MergeTracks(from, into int64) error {
	_, err := s.Merge("track", from, into, MergeOptions{})
	return err
}

// mergeOne does one merge and writes it down. grp ties merges together that were done in one go; 0 starts a new one.
func mergeOne(tx *sql.Tx, grp int64, kind string, from, into int64, picture bool, along func() ([]SharedAlbum, error)) (int64, error) {
	k := mergeTables[kind]
	// a write comes first: with the lock in hand nothing changes between reading the rows and moving them
	r, err := tx.Exec(`INSERT INTO merges(grp,at,kind,from_id,into_id) VALUES(?,?,?,?,?)`, grp, time.Now().Unix(), kind, from, into)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	if grp == 0 {
		grp = id
	}
	var n int
	q := `SELECT count(*) FROM ` + k.table + ` WHERE id IN (?,?)`
	if kind == "track" {
		q = `SELECT 2*count(*) FROM tracks a JOIN tracks b ON b.album_id=a.album_id WHERE a.id=? AND b.id=?`
	}
	if err := tx.QueryRow(q, from, into).Scan(&n); err != nil {
		return 0, err
	}
	if n != 2 {
		return 0, UserError(k.missing)
	}
	var albums []SharedAlbum
	if along != nil {
		if albums, err = along(); err != nil {
			return 0, err
		}
	}
	plays, sub, err := mergeFacts(tx, kind, from)
	if err != nil {
		return 0, err
	}
	rec := mergeRecord{Kind: kind, From: from, Into: into, Gone: tableRows{}, Kept: tableRows{}}
	item := func(kind string, id int64, kept bool) error {
		_, err := tx.Exec(`INSERT INTO merge_items(merge_id,kind,item_id,kept) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, grp, kind, id, kept)
		return err
	}
	if err := errors.Join(item(kind, from, false), item(kind, into, true)); err != nil {
		return 0, err
	}
	switch kind {
	case "artist":
		err = mergeArtist(tx, &rec, picture, item)
	case "album":
		err = mergeAlbum(tx, &rec, picture, item)
	default:
		if err = mergeTrack(tx, &rec); err == nil {
			err = rebuildTrackStats(tx, into)
		}
	}
	if err != nil {
		return 0, err
	}
	if rec.Image != "" { // of two merges that gave the same thing a picture, the last one has to be undone first
		if err := item(kind+" picture", into, false); err != nil {
			return 0, err
		}
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return 0, err
	}
	image := map[string]int{"artist": 3, "album": 3}[kind]
	var was, now string
	if image > 0 {
		was, now = rec.Gone.text(k.table, 0, image), rec.Kept.text(k.table, 0, image)
	}
	if _, err := tx.Exec(`UPDATE merges SET grp=?,from_name=?,into_name=?,sub=?,plays=?,from_image=?,into_image=?,data=? WHERE id=?`,
		grp, rec.Gone.text(k.table, 0, 1), rec.Kept.text(k.table, 0, 1), sub, plays, was, now, string(data), id); err != nil {
		return 0, err
	}
	for _, a := range albums {
		if _, err := mergeOne(tx, grp, "album", a.From, a.Into, false, nil); err != nil {
			return 0, err
		}
	}
	return grp, nil
}

// mergeFacts: how often it was played, and whose album or track it is.
func mergeFacts(tx *sql.Tx, kind string, id int64) (plays int, sub string, err error) {
	names := func(table string) string {
		return `coalesce((SELECT group_concat(name,', ') FROM (SELECT ar.name FROM ` + table + `_artists x JOIN artists ar ON ar.id=x.artist_id WHERE x.` + table + `_id=?1 ORDER BY x.is_primary DESC, ar.id)),'')`
	}
	q := map[string]string{
		"artist": `SELECT coalesce(sum(s.plays),0),'' FROM track_artists x JOIN track_stats s ON s.track_id=x.track_id WHERE x.artist_id=?1`,
		"album":  `SELECT coalesce(sum(s.plays),0),` + names("album") + ` FROM tracks t JOIN track_stats s ON s.track_id=t.id WHERE t.album_id=?1`,
		"track":  `SELECT coalesce((SELECT plays FROM track_stats WHERE track_id=?1),0),` + names("track"),
	}[kind]
	err = tx.QueryRow(q, id).Scan(&plays, &sub)
	return plays, sub, err
}

// readSide writes down the rows an artist, album or track has in the tables every kind shares.
func readSide(tx *sql.Tx, t tableRows, kind string, id int64) error {
	return errors.Join(
		t.read(tx, mergeTables[kind].table, `id=?`, id),
		t.read(tx, "aliases", `kind=? AND item_id=?`, kind, id),
		t.read(tx, "links", `kind=? AND item_id=?`, kind, id),
		t.read(tx, "settings", `k=?`, ownPictureKey(kind, id)))
}

// mergePicture: the kept side gets the picture of the other one when it has none, or when that was asked for.
func mergePicture(tx *sql.Tx, r *mergeRecord, asked bool) error {
	table := mergeTables[r.Kind].table
	was, now := r.Gone.text(table, 0, 3), r.Kept.text(table, 0, 3)
	if was == "" || was == now || (now != "" && !asked) {
		return nil
	}
	r.Image = was
	if _, err := tx.Exec(`UPDATE `+table+` SET image=? WHERE id=?`, was, r.Into); err != nil {
		return err
	}
	if !asked { // what was decided about that picture comes along with it
		_, err := tx.Exec(`INSERT INTO settings(k,v) SELECT ?,v FROM settings WHERE k=? ON CONFLICT(k) DO UPDATE SET v=excluded.v`, ownPictureKey(r.Kind, r.Into), ownPictureKey(r.Kind, r.From))
		return err
	}
	_, err := tx.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, ownPictureKey(r.Kind, r.Into), PictureChosen)
	return err
}

func mergeArtist(tx *sql.Tx, r *mergeRecord, picture bool, item func(string, int64, bool) error) error {
	from, into := r.From, r.Into
	if err := errors.Join(readSide(tx, r.Gone, "artist", from), readSide(tx, r.Kept, "artist", into),
		r.Gone.read(tx, "track_artists", `artist_id=?`, from),
		r.Gone.read(tx, "album_artists", `artist_id=?`, from),
		r.Gone.read(tx, "artist_genres", `artist_id=?`, from),
		r.Gone.read(tx, "genre_tries", `artist_id=?`, from),
		r.Kept.read(tx, "track_artists", `artist_id=? AND track_id IN (SELECT track_id FROM track_artists WHERE artist_id=?)`, into, from),
		r.Kept.read(tx, "album_artists", `artist_id=? AND album_id IN (SELECT album_id FROM album_artists WHERE artist_id=?)`, into, from)); err != nil {
		return err
	}
	for _, kind := range []string{"track", "album"} {
		for i := range r.Gone[kind+"_artists"] {
			if err := item(kind, r.Gone.num(kind+"_artists", i, 0), false); err != nil {
				return err
			}
		}
	}
	if err := execAll(tx, []any{into, from},
		`INSERT INTO track_artists(track_id,artist_id,is_primary) SELECT track_id,?1,is_primary FROM track_artists WHERE artist_id=?2 ON CONFLICT(track_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`INSERT INTO album_artists(album_id,artist_id,is_primary) SELECT album_id,?1,is_primary FROM album_artists WHERE artist_id=?2 ON CONFLICT(album_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`UPDATE OR IGNORE aliases SET item_id=?1, is_primary=0 WHERE kind='artist' AND item_id=?2`,
		`UPDATE OR IGNORE links SET item_id=?1 WHERE kind='artist' AND item_id=?2`); err != nil {
		return err
	}
	if err := mergePicture(tx, r, picture); err != nil {
		return err
	}
	return execAll(tx, []any{from}, `DELETE FROM aliases WHERE kind='artist' AND item_id=?`, `DELETE FROM links WHERE kind='artist' AND item_id=?`,
		`DELETE FROM image_tries WHERE kind='artist' AND item_id=?`, `DELETE FROM settings WHERE k='own_picture:artist:'||?`, `DELETE FROM artists WHERE id=?`)
}

func mergeAlbum(tx *sql.Tx, r *mergeRecord, picture bool, item func(string, int64, bool) error) error {
	from, into := r.From, r.Into
	if err := errors.Join(readSide(tx, r.Gone, "album", from), readSide(tx, r.Kept, "album", into)); err != nil {
		return err
	}
	for _, x := range []struct {
		t  tableRows
		id int64
	}{{r.Gone, from}, {r.Kept, into}} {
		if err := errors.Join(x.t.read(tx, "album_artists", `album_id=?`, x.id), x.t.read(tx, "album_years", `album_id=?`, x.id)); err != nil {
			return err
		}
	}
	tracks := func(album int64) (ids []int64, keys []string, err error) {
		rows, err := tx.Query(`SELECT id,title FROM tracks WHERE album_id=? ORDER BY id`, album)
		if err != nil {
			return nil, nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var title string
			if err := rows.Scan(&id, &title); err != nil {
				return nil, nil, err
			}
			ids, keys = append(ids, id), append(keys, Key(title))
		}
		return ids, keys, rows.Err()
	}
	ids, keys, err := tracks(into)
	if err != nil {
		return err
	}
	target := map[string]int64{}
	for i, id := range ids {
		target[keys[i]] = id
	}
	if ids, keys, err = tracks(from); err != nil {
		return err
	}
	for i, id := range ids {
		if err := item("track", id, false); err != nil {
			return err
		}
		dst, same := target[keys[i]]
		if !same {
			if _, err := tx.Exec(`UPDATE tracks SET album_id=? WHERE id=?`, into, id); err != nil {
				return err
			}
			r.Moved = append(r.Moved, id)
			continue
		}
		sub := mergeRecord{Kind: "track", From: id, Into: dst, Gone: tableRows{}, Kept: tableRows{}}
		if err := errors.Join(item("track", dst, true), mergeTrack(tx, &sub), rebuildTrackStats(tx, dst)); err != nil {
			return err
		}
		r.Tracks = append(r.Tracks, sub)
	}
	if err := execAll(tx, []any{into, from},
		`INSERT INTO album_artists(album_id,artist_id,is_primary) SELECT ?1,artist_id,is_primary FROM album_artists WHERE album_id=?2 ON CONFLICT(album_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`UPDATE OR IGNORE aliases SET item_id=?1, is_primary=0 WHERE kind='album' AND item_id=?2`,
		`UPDATE OR IGNORE links SET item_id=?1 WHERE kind='album' AND item_id=?2`,
		`UPDATE albums SET mbid=(SELECT mbid FROM albums WHERE id=?2) WHERE id=?1 AND (mbid IS NULL OR mbid='')`,
		`INSERT INTO album_years(album_id,year) SELECT ?1,year FROM album_years WHERE album_id=?2 AND year>0
		 ON CONFLICT(album_id) DO UPDATE SET year=excluded.year WHERE album_years.year=0`); err != nil {
		return err
	}
	if err := mergePicture(tx, r, picture); err != nil {
		return err
	}
	if err := execAll(tx, []any{from}, `DELETE FROM aliases WHERE kind='album' AND item_id=?`, `DELETE FROM links WHERE kind='album' AND item_id=?`,
		`DELETE FROM image_tries WHERE kind='album' AND item_id=?`, `DELETE FROM settings WHERE k='own_picture:album:'||?`,
		`DELETE FROM settings WHERE k='discs:'||?`, `DELETE FROM albums WHERE id=?`); err != nil {
		return err
	}
	// the disc layout of the kept album no longer matches its tracks: look it up again
	_, err = tx.Exec(`DELETE FROM settings WHERE k='discs:'||?`, into)
	return err
}

// mergeTrack moves listens, credits, spellings and "now playing" and removes the track. Of two listens at the very
// same second one stays. Call rebuildTrackStats for the kept track afterwards.
func mergeTrack(tx *sql.Tx, r *mergeRecord) (err error) {
	from, into := r.From, r.Into
	for _, x := range []struct {
		t  tableRows
		id int64
	}{{r.Gone, from}, {r.Kept, into}} {
		if err := errors.Join(x.t.read(tx, "tracks", `id=?`, x.id), x.t.read(tx, "aliases", `kind='track' AND item_id=?`, x.id), x.t.read(tx, "track_artists", `track_id=?`, x.id)); err != nil {
			return err
		}
	}
	if err := r.Gone.read(tx, "listens", `track_id=?`, from); err != nil {
		return err
	}
	if err := tx.QueryRow(`SELECT NOT EXISTS (SELECT 1 FROM listens WHERE track_id=?)`, into).Scan(&r.Unplayed); err != nil {
		return err
	}
	if r.Clash, err = column[int64](tx.Query(`SELECT ts FROM listens WHERE track_id=? AND ts IN (SELECT ts FROM listens WHERE track_id=?)`, into, from)); err != nil {
		return err
	}
	if len(r.Clash) > 0 {
		for _, table := range []string{"heard_as", "heard_too"} {
			if err := r.Gone.read(tx, table, `track_id=? AND ts IN (SELECT ts FROM listens WHERE track_id=?)`, from, into); err != nil {
				return err
			}
		}
		// which merge a listen at that second belongs to only shows when the last one is undone first
		if _, err := tx.Exec(`INSERT OR IGNORE INTO merge_items(merge_id,kind,item_id,kept) SELECT merge_id,'same second',item_id,0 FROM merge_items WHERE kind='track' AND item_id=? AND kept=1`, into); err != nil {
			return err
		}
	}
	if err := execAll(tx, []any{into, from},
		`UPDATE OR IGNORE listens SET track_id=?1 WHERE track_id=?2`,
		`INSERT INTO track_artists(track_id,artist_id,is_primary) SELECT ?1,artist_id,is_primary FROM track_artists WHERE track_id=?2 ON CONFLICT(track_id,artist_id) DO UPDATE SET is_primary=MAX(is_primary,excluded.is_primary)`,
		`UPDATE OR IGNORE aliases SET item_id=?1, is_primary=0 WHERE kind='track' AND item_id=?2`,
		`UPDATE tracks SET duration=(SELECT duration FROM tracks WHERE id=?2) WHERE id=?1 AND duration=0`,
		`UPDATE playing SET track_id=?1 WHERE track_id=?2`); err != nil { // "now playing" must not point at a track that is gone
		return err
	}
	return execAll(tx, []any{from}, `DELETE FROM listens WHERE track_id=?`, `DELETE FROM aliases WHERE kind='track' AND item_id=?`,
		`DELETE FROM track_stats WHERE track_id=?`, `DELETE FROM tracks WHERE id=?`)
}

// rebuildTrackStats recounts a track: moving listens between tracks does not fire the track_stats triggers.
func rebuildTrackStats(tx execer, id int64) error {
	return execAll(tx, []any{id}, `DELETE FROM track_stats WHERE track_id=?`,
		`INSERT INTO track_stats(track_id,plays,first_ts,last_ts) SELECT track_id,count(*),min(ts),max(ts) FROM listens WHERE track_id=? GROUP BY track_id`)
}

// keepHeard writes down how a listen was sent when it lands on something that was merged, so undoing the merge
// can still tell where it belongs.
func keepHeard(tx execer, trackID int64, l Listen) error {
	if merged, err := onMerged(tx, trackID); err != nil || !merged {
		return err
	}
	ts := l.TS
	l.TS, l.Client = 0, ""
	sent, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO heard_as(track_id,ts,sent) VALUES(?,?,?)`, trackID, ts, string(sent))
	return err
}

// keepSecond writes down a listen that does not count, because the merged item was already played at that moment
// (track, ts). Without the merge it can be of something else: undoing sends it through the front door again. window is
// within how many seconds it was compared, 0 for only the same second. The same thing sent again is left out.
func keepSecond(tx execer, track, ts int64, l Listen, window int64) error {
	if merged, err := onMerged(tx, track); err != nil || !merged {
		return err
	}
	name := func(l Listen) string {
		k := PlayKey(l.Artists[0], l.Track)
		if window == 0 {
			k += "\x00" + Key(strings.Join(l.Artists, "\x00")) + "\x00" + Key(l.Album)
		}
		return k
	}
	var shown string
	switch err := tx.QueryRow(`SELECT sent FROM heard_as WHERE track_id=? AND ts=?`, track, ts).Scan(&shown); {
	case err == nil:
		var s Listen
		if json.Unmarshal([]byte(shown), &s) == nil && len(s.Artists) > 0 && name(s) == name(l) {
			return nil
		}
	case !errors.Is(err, sql.ErrNoRows):
		return err
	}
	at, client := l.TS, l.Client
	l.TS, l.Client = 0, ""
	sent, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT OR IGNORE INTO heard_too(track_id,ts,name,at,near,client,sent) VALUES(?,?,?,?,?,?,?)`, track, ts, name(l), at, window, client, string(sent))
	return err
}

// keepCredits writes down which artists such a listen added to a track or album: undoing takes away what only came
// from listens that go elsewhere.
func keepCredits(tx execer, trackID int64, added []credit) error {
	if len(added) == 0 {
		return nil
	}
	if merged, err := onMerged(tx, trackID); err != nil || !merged {
		return err
	}
	for _, c := range added {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO later_credits(kind,item_id,artist_id) VALUES(?,?,?)`, c.kind, c.id, c.artist); err != nil {
			return err
		}
	}
	return nil
}

// onMerged: this track, its album or one of its artists is part of a merge that can be undone.
func onMerged(tx execer, trackID int64) (merged bool, err error) {
	err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges) AND (EXISTS (SELECT 1 FROM merge_items WHERE kind='track' AND item_id=?1)
		OR EXISTS (SELECT 1 FROM merge_items i JOIN tracks t ON t.album_id=i.item_id WHERE i.kind='album' AND t.id=?1)
		OR EXISTS (SELECT 1 FROM merge_items i JOIN track_artists x ON x.artist_id=i.item_id WHERE i.kind='artist' AND x.track_id=?1))`, trackID).Scan(&merged)
	return merged, err
}

// ErrMergeGone: there is no such merge (any more).
var ErrMergeGone = UserError("This merge was already undone")

// UndoMerge takes a merge apart again, with everything that was merged in the same go. It returns the item that came
// back. What was changed since stays: a new name, a new picture, deleted listens. dir is where the pictures are.
func (s *Store) UndoMerge(id int64, dir string) (kind string, from int64, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE merges SET at=at WHERE grp=?`, id); err != nil { // takes the write lock before anything is read
		return "", 0, err
	}
	stored, err := column[string](tx.Query(`SELECT data FROM merges WHERE grp=? ORDER BY id DESC`, id)) // last one first
	if err != nil {
		return "", 0, err
	}
	if len(stored) == 0 {
		return "", 0, ErrMergeGone
	}
	if why, _, err := undoBlocked(tx, id); err != nil {
		return "", 0, err
	} else if why != "" {
		return "", 0, UserError(why)
	}
	splits, err := splitArtists(tx)
	if err != nil {
		return "", 0, err
	}
	images, err := column[string](tx.Query(`SELECT from_image FROM merges WHERE grp=?1 UNION SELECT into_image FROM merges WHERE grp=?1`, id))
	if err != nil {
		return "", 0, err
	}
	for _, raw := range stored {
		r, err := readRecord(raw)
		if err != nil {
			return "", 0, err
		}
		if ok, err := sameKept(tx, &r); err != nil {
			return "", 0, err
		} else if !ok {
			return "", 0, UserError(undoLost)
		}
		r.useSplits(splits)
		switch r.Kind {
		case "artist":
			err = undoArtist(tx, &r)
		case "album":
			err = undoAlbum(tx, &r)
		case "track":
			err = undoTrack(tx, &r)
		default:
			err = errors.New("merge record: unknown kind")
		}
		if err != nil {
			return "", 0, err
		}
		kind, from = r.Kind, r.From
	}
	more, err := sortHeard(tx, id)
	if err != nil {
		return "", 0, err
	}
	if err := execAll(tx, []any{id}, `DELETE FROM merge_items WHERE merge_id=?`, `DELETE FROM merges WHERE grp=?`); err != nil {
		return "", 0, err
	}
	emptied, err := dropEmptied(tx)
	if err != nil {
		return "", 0, err
	}
	images = append(append(images, more...), emptied...)
	if err := execAll(tx, nil, `DELETE FROM heard_as WHERE NOT EXISTS (SELECT 1 FROM merges)`, `DELETE FROM heard_too WHERE NOT EXISTS (SELECT 1 FROM merges)`, `DELETE FROM later_credits WHERE NOT EXISTS (SELECT 1 FROM merges)`); err != nil {
		return "", 0, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	s.DeleteUnreferencedImage(dir, images...)
	return kind, from, nil
}

const (
	undoLater = "Something in this was merged again later. Undo that merge first"
	undoLost  = "What this was merged into no longer exists, so it can't be undone"
	undoTaken = "An older version of Playtrail was used after this merge, so it can't be undone"
)

// undoBlocked says why a merge cannot be undone now, with the id of the merge that has to go first.
func undoBlocked(q execer, grp int64) (why string, first int64, err error) {
	var lost bool
	if err := q.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges m WHERE m.grp=? AND NOT CASE m.kind WHEN 'artist' THEN EXISTS (SELECT 1 FROM artists WHERE id=m.into_id)
		WHEN 'album' THEN EXISTS (SELECT 1 FROM albums WHERE id=m.into_id) ELSE EXISTS (SELECT 1 FROM tracks WHERE id=m.into_id) END)`, grp).Scan(&lost); err != nil {
		return "", 0, err
	}
	// two merges into the same thing do not depend on each other, everything else they share does
	err = q.QueryRow(`SELECT later.merge_id FROM merge_items mine JOIN merge_items later ON later.kind=mine.kind AND later.item_id=mine.item_id
		WHERE mine.merge_id=? AND later.merge_id>mine.merge_id AND NOT (mine.kept AND later.kept) ORDER BY later.merge_id DESC LIMIT 1`, grp).Scan(&first)
	switch {
	case err == nil:
		return undoLater, first, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", 0, err
	case lost:
		return undoLost, 0, nil
	}
	var taken bool
	if err := q.QueryRow(`SELECT EXISTS (SELECT 1 FROM merges m WHERE m.grp=? AND CASE m.kind WHEN 'artist' THEN EXISTS (SELECT 1 FROM artists WHERE id=m.from_id)
		WHEN 'album' THEN EXISTS (SELECT 1 FROM albums WHERE id=m.from_id) ELSE EXISTS (SELECT 1 FROM tracks WHERE id=m.from_id) END)`, grp).Scan(&taken); err != nil {
		return "", 0, err
	}
	if taken {
		return undoTaken, 0, nil
	}
	return "", 0, nil
}

// splitArtists: which artists took the place of one that was split after a merge, the first name first.
func splitArtists(tx *sql.Tx) (map[int64][]int64, error) {
	rows, err := tx.Query(`SELECT item_id,artist_id FROM later_credits WHERE kind IN ('split','split first') ORDER BY item_id, kind='split first' DESC, artist_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var old, now int64
		if err := rows.Scan(&old, &now); err != nil {
			return nil, err
		}
		out[old] = append(out[old], now)
	}
	return out, rows.Err()
}

// useSplits puts those artists in the credits of an album or track that were written down before the split.
func (r *mergeRecord) useSplits(splits map[int64][]int64) {
	if len(splits) == 0 || r.Kind == "artist" {
		return
	}
	for _, t := range []tableRows{r.Gone, r.Kept} {
		for _, table := range []string{"track_artists", "album_artists"} {
			at := map[int64]int{}
			var out [][]any
			var put func(item any, artist, primary int64, deep int)
			put = func(item any, artist, primary int64, deep int) {
				if parts := splits[artist]; len(parts) > 0 && deep < 8 {
					for i, p := range parts {
						if i > 0 {
							primary = 0
						}
						put(item, p, primary, deep+1)
					}
					return
				}
				if i, ok := at[artist]; ok {
					was, _ := out[i][2].(int64)
					out[i][2] = max(was, primary)
					return
				}
				at[artist] = len(out)
				out = append(out, []any{item, artist, primary})
			}
			for i, row := range t[table] {
				put(row[0], t.num(table, i, 1), t.num(table, i, 2), 0)
			}
			t[table] = out
		}
	}
	for i := range r.Tracks {
		r.Tracks[i].useSplits(splits)
	}
}

// putItem brings back the artist, album or track itself. An id from elsewhere that something else has by now stays there.
func putItem(tx *sql.Tx, r *mergeRecord) error {
	table := mergeTables[r.Kind].table
	if len(r.Gone[table]) != 1 {
		return errors.New("merge record: no " + r.Kind)
	}
	row := slices.Clone(r.Gone[table][0])
	last := len(row) - 1
	for _, c := range []struct {
		col  int
		name string
	}{{last, "koito_id"}, {2, "mbid"}} {
		if c.name == "mbid" && r.Kind != "artist" { // only unique for artists
			continue
		}
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE `+c.name+`=?)`, row[c.col]).Scan(&taken); err != nil {
			return err
		}
		if taken {
			row[c.col] = nil
		}
	}
	var taken bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id=?)`, r.From).Scan(&taken); err != nil {
		return err
	}
	if taken { // this version never gives such an id away
		return UserError(undoTaken)
	}
	return putRow(tx, table, row)
}

// sameKept: the kept item is still the one from the merge. An older version can have restored a backup of another
// library without clearing the merges.
func sameKept(tx *sql.Tx, r *mergeRecord) (same bool, err error) {
	for i := range r.Kept["aliases"] {
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM aliases WHERE kind=? AND item_id=? AND key=?)`, r.Kind, r.Into, r.Kept.text("aliases", i, 3)).Scan(&same); err != nil || same {
			return same, err
		}
	}
	return len(r.Kept["aliases"]) == 0, nil
}

// giveNameBack: the kept item got the name of the one that comes back. Two with one name cannot be told apart, so it
// goes by its own name again.
func giveNameBack(tx *sql.Tx, r *mergeRecord) error {
	k := renameKinds[r.Kind]
	was, now := r.Kept.text(k.table, 0, 1), ""
	if err := tx.QueryRow(`SELECT `+k.col+` FROM `+k.table+` WHERE id=?`, r.Into).Scan(&now); err != nil || Key(now) == Key(was) {
		return err
	}
	clash := func(name string) ([]int64, error) {
		return column[int64](tx.Query(strings.TrimSuffix(k.clash, " LIMIT 1"), Key(name), r.Into))
	}
	if with, err := clash(now); err != nil || !slices.Contains(with, r.From) {
		return err
	}
	if with, err := clash(was); err != nil || len(with) > 0 {
		return err
	}
	if _, err := tx.Exec(`UPDATE `+k.table+` SET `+k.col+`=? WHERE id=?`, was, r.Into); err != nil {
		return err
	}
	for i := range r.Kept["aliases"] {
		if r.Kept.text("aliases", i, 3) == Key(now) {
			return nil // it was known by that name before the merge too
		}
	}
	_, err := tx.Exec(`DELETE FROM aliases WHERE kind=? AND item_id=? AND key=?`, r.Kind, r.Into, Key(now))
	return err
}

// undoSide gives back the spellings, links and picture.
func undoSide(tx *sql.Tx, r *mergeRecord) error {
	table, name := mergeTables[r.Kind].table, mergeTables[r.Kind].name
	var now string
	if err := tx.QueryRow(`SELECT `+name+` FROM `+table+` WHERE id=?`, r.Into).Scan(&now); err != nil {
		return err
	}
	had := map[string]bool{}
	for i := range r.Kept["aliases"] {
		had[r.Kept.text("aliases", i, 2)] = true
	}
	for i, row := range r.Gone["aliases"] {
		// the spelling it has now stays: it may have been given the name of the other one since
		if alias := r.Gone.text("aliases", i, 2); !had[alias] && Key(alias) != Key(now) {
			if _, err := tx.Exec(`DELETE FROM aliases WHERE kind=? AND item_id=? AND alias=?`, r.Kind, r.Into, alias); err != nil {
				return err
			}
		}
		if err := putRow(tx, "aliases", row); err != nil {
			return err
		}
	}
	for _, row := range r.Gone["links"] {
		if len(r.Kept["links"]) == 0 {
			if _, err := tx.Exec(`DELETE FROM links WHERE kind=? AND item_id=?`, r.Kind, r.Into); err != nil {
				return err
			}
		}
		if err := putRow(tx, "links", row); err != nil {
			return err
		}
	}
	for _, row := range r.Gone["settings"] {
		if err := putRow(tx, "settings", row); err != nil {
			return err
		}
	}
	if r.Image == "" {
		return nil
	}
	res, err := tx.Exec(`UPDATE `+table+` SET image=? WHERE id=? AND image=?`, r.Kept[table][0][3], r.Into, r.Image)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return passUndo(tx, r) // it got another picture since
	}
	if _, err := tx.Exec(`DELETE FROM settings WHERE k=?`, ownPictureKey(r.Kind, r.Into)); err != nil {
		return err
	}
	for _, row := range r.Kept["settings"] {
		if err := putRow(tx, "settings", row); err != nil {
			return err
		}
	}
	return nil
}

// passUndo: the kept item got another picture since the merge, and that choice can still be undone. It then goes back to
// the picture from before the merge, not to the one that belongs to the item that came back.
func passUndo(tx *sql.Tx, r *mergeRecord) error {
	key := oldPictureKey(r.Kind, r.Into, r.Image)
	var at string
	switch err := tx.QueryRow(`SELECT v FROM settings WHERE k=?`, key).Scan(&at); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	was, decided := r.Kept.text(mergeTables[r.Kind].table, 0, 3), r.Kept.text("settings", 0, 1)
	if _, err := tx.Exec(`UPDATE settings SET v=? WHERE k=?`, insteadOf(was, decided, at), key); err != nil || was == "" {
		return err
	}
	_, err := tx.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO NOTHING`, oldPictureKey(r.Kind, r.Into, was), at)
	return err
}

func undoArtist(tx *sql.Tx, r *mergeRecord) error {
	// a listen since may have given the id of the one that went away to the kept artist
	if mbid := r.Gone.text("artists", 0, 2); mbid != "" && r.Kept.text("artists", 0, 2) == "" {
		if _, err := tx.Exec(`UPDATE artists SET mbid=NULL WHERE id=? AND mbid=?`, r.Into, mbid); err != nil {
			return err
		}
	}
	if err := errors.Join(putItem(tx, r), undoSide(tx, r)); err != nil {
		return err
	}
	for _, table := range []string{"artist_genres", "genre_tries"} {
		for _, row := range r.Gone[table] {
			if err := putRow(tx, table, row); err != nil {
				return err
			}
		}
	}
	for _, kind := range []string{"track", "album"} {
		table := kind + "_artists"
		was := map[int64]int64{}
		for i := range r.Kept[table] {
			was[r.Kept.num(table, i, 0)] = r.Kept.num(table, i, 2)
		}
		for i, row := range r.Gone[table] {
			id := r.Gone.num(table, i, 0)
			var there bool
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+kind+`s WHERE id=?)`, id).Scan(&there); err != nil {
				return err
			}
			if !there {
				continue
			}
			if err := putRow(tx, table, row); err != nil {
				return err
			}
			if err := uncredit(tx, table, id, r.Into, was); err != nil {
				return err
			}
		}
	}
	return giveNameBack(tx, r)
}

// uncredit takes a credit away that came from the merge, or gives it back the role it had.
func uncredit(tx *sql.Tx, table string, item, artist int64, was map[int64]int64) (err error) {
	col := strings.TrimSuffix(table, "_artists") + "_id"
	if primary, had := was[item]; had {
		_, err = tx.Exec(`UPDATE `+table+` SET is_primary=? WHERE `+col+`=? AND artist_id=?`, primary, item, artist)
	} else {
		_, err = tx.Exec(`DELETE FROM `+table+` WHERE `+col+`=? AND artist_id=?`, item, artist)
	}
	return err
}

// undoCredits is for an album or track: the one that came back gets its artists, the kept one loses what it got.
func undoCredits(tx *sql.Tx, r *mergeRecord, table string) error {
	had := map[int64]int64{}
	for i := range r.Kept[table] {
		had[r.Kept.num(table, i, 1)] = r.Kept.num(table, i, 2)
	}
	for i, row := range r.Gone[table] {
		artist := r.Gone.num(table, i, 1)
		primary, kept := had[artist]
		if table == "album_artists" && !kept { // a track that stays can still be by this artist
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM tracks t JOIN track_artists x ON x.track_id=t.id WHERE t.album_id=? AND x.artist_id=?
				AND NOT EXISTS (SELECT 1 FROM later_credits c WHERE c.kind='track' AND c.item_id=t.id AND c.artist_id=x.artist_id))`, r.Into, artist).Scan(&kept); err != nil {
				return err
			}
		}
		was := map[int64]int64{}
		if kept {
			was[r.Into] = primary
		}
		if err := uncredit(tx, table, r.Into, artist, was); err != nil {
			return err
		}
		var there bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM artists WHERE id=?)`, artist).Scan(&there); err != nil {
			return err
		}
		if there { // it may have been split since
			if err := putRow(tx, table, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func undoAlbum(tx *sql.Tx, r *mergeRecord) error {
	if err := errors.Join(putItem(tx, r), undoSide(tx, r)); err != nil {
		return err
	}
	if mbid := r.Gone.text("albums", 0, 2); mbid != "" && r.Kept.text("albums", 0, 2) == "" {
		if _, err := tx.Exec(`UPDATE albums SET mbid=NULL WHERE id=? AND mbid=?`, r.Into, mbid); err != nil {
			return err
		}
	}
	for _, id := range r.Moved {
		if _, err := tx.Exec(`UPDATE tracks SET album_id=? WHERE id=? AND album_id=?`, r.From, id, r.Into); err != nil {
			return err
		}
	}
	for i := len(r.Tracks) - 1; i >= 0; i-- { // last one first
		var there bool // the kept track can be gone when nothing was left on it
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id=?)`, r.Tracks[i].Into).Scan(&there); err != nil {
			return err
		}
		if !there {
			continue
		}
		if err := undoTrack(tx, &r.Tracks[i]); err != nil {
			return err
		}
	}
	if err := undoCredits(tx, r, "album_artists"); err != nil {
		return err
	}
	// its own artists were split since: take those of its tracks
	if _, err := tx.Exec(`INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) SELECT t.album_id,x.artist_id,max(x.is_primary) FROM tracks t JOIN track_artists x ON x.track_id=t.id
		WHERE t.album_id=?1 AND NOT EXISTS (SELECT 1 FROM album_artists WHERE album_id=?1) GROUP BY x.artist_id`, r.From); err != nil {
		return err
	}
	if y := r.Gone.num("album_years", 0, 1); y > 0 && r.Kept.num("album_years", 0, 1) == 0 {
		if _, err := tx.Exec(`DELETE FROM album_years WHERE album_id=? AND year=?`, r.Into, y); err != nil {
			return err
		}
		for _, row := range r.Kept["album_years"] {
			if err := putRow(tx, "album_years", row); err != nil {
				return err
			}
		}
	}
	for _, row := range r.Gone["album_years"] {
		if err := putRow(tx, "album_years", row); err != nil {
			return err
		}
	}
	if err := giveNameBack(tx, r); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM settings WHERE k='discs:'||?`, r.Into)
	return err
}

func undoTrack(tx *sql.Tx, r *mergeRecord) error {
	if err := errors.Join(putItem(tx, r), undoSide(tx, r), undoCredits(tx, r, "track_artists"), giveNameBack(tx, r)); err != nil {
		return err
	}
	if d := r.Gone.num("tracks", 0, 4); d > 0 && r.Kept.num("tracks", 0, 4) == 0 {
		if _, err := tx.Exec(`UPDATE tracks SET duration=0 WHERE id=? AND duration=?`, r.Into, d); err != nil {
			return err
		}
	}
	for i, row := range r.Gone["listens"] {
		ts := r.Gone.num("listens", i, 1)
		if slices.Contains(r.Deleted, ts) {
			continue
		}
		if slices.Contains(r.Clash, ts) {
			if err := putRow(tx, "listens", row); err != nil {
				return err
			}
			continue
		}
		// one that was deleted since stays deleted
		if _, err := tx.Exec(`UPDATE OR IGNORE listens SET track_id=? WHERE track_id=? AND ts=?`, r.From, r.Into, ts); err != nil {
			return err
		}
	}
	for _, table := range []string{"heard_as", "heard_too"} {
		for i, row := range r.Gone[table] {
			if slices.Contains(r.Deleted, r.Gone.num(table, i, 1)) {
				continue
			}
			if err := putRow(tx, table, row); err != nil {
				return err
			}
		}
	}
	// all listens of either can have gone elsewhere, when a merge from before this one was undone first
	for id, played := range map[int64]bool{r.From: len(r.Gone["listens"]) > 0, r.Into: !r.Unplayed} {
		if !played {
			continue
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO later_credits(kind,item_id,artist_id) VALUES('empty',?,0)`, id); err != nil {
			return err
		}
	}
	return errors.Join(rebuildTrackStats(tx, r.From), rebuildTrackStats(tx, r.Into))
}

// sortHeard takes the listens that came in after the merge through the front door again, with the names they were
// sent with. Tracks and albums that are empty after that were made by those listens, and go away.
func sortHeard(tx *sql.Tx, grp int64) (images []string, err error) {
	type heard struct {
		track, ts int64
		sent      string
		second    bool // from heard_too
		at        int64
		window    int64
		client    string
	}
	var all []heard
	rows, err := tx.Query(`SELECT h.track_id,h.ts,h.sent,h.second,h.at,h.near,h.client
		FROM (SELECT track_id,ts,sent,0 AS second,ts AS at,0 AS near,'' AS client FROM heard_as UNION ALL SELECT track_id,ts,sent,1,at,near,client FROM heard_too) h JOIN tracks t ON t.id=h.track_id
		WHERE EXISTS (SELECT 1 FROM merge_items WHERE merge_id=?1 AND (kind='track' AND item_id=t.id OR kind='album' AND item_id=t.album_id))
		OR EXISTS (SELECT 1 FROM track_artists x JOIN merge_items i ON i.kind='artist' AND i.item_id=x.artist_id WHERE i.merge_id=?1 AND x.track_id=t.id) ORDER BY h.second,h.ts,h.at`, grp)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h heard
		if err := rows.Scan(&h.track, &h.ts, &h.sent, &h.second, &h.at, &h.window, &h.client); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, h)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	// first without the credits later listens added; the ones that belong there come back below
	tracks, albums := map[int64]bool{}, map[int64]bool{}
	for _, h := range all {
		if tracks[h.track] {
			continue
		}
		tracks[h.track] = true
		var album int64
		if err := tx.QueryRow(`SELECT album_id FROM tracks WHERE id=?`, h.track).Scan(&album); err != nil {
			return nil, err
		}
		albums[album] = true
		if _, err := tx.Exec(`DELETE FROM track_artists WHERE track_id=?1 AND artist_id IN (SELECT artist_id FROM later_credits WHERE kind='track' AND item_id=?1)`, h.track); err != nil {
			return nil, err
		}
	}
	for album := range albums {
		if _, err := tx.Exec(`DELETE FROM album_artists WHERE album_id=?1 AND artist_id IN (SELECT artist_id FROM later_credits WHERE kind='album' AND item_id=?1)`, album); err != nil {
			return nil, err
		}
	}
	for track := range tracks {
		if _, err := tx.Exec(`DELETE FROM heard_too WHERE track_id=?`, track); err != nil { // they go in again below
			return nil, err
		}
	}
	type waiting struct {
		track int64
		l     Listen
		dur   int
		sent  string
	}
	var wait []waiting
	settle := func() error {
		for _, w := range wait {
			res, err := tx.Exec(`INSERT OR IGNORE INTO listens(track_id,ts,client,duration) VALUES(?,?,?,?)`, w.track, w.l.TS, w.l.Client, nullDur(w.dur))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				err = keepSecond(tx, w.track, w.l.TS, w.l, 0)
			} else {
				_, err = tx.Exec(`INSERT INTO heard_as(track_id,ts,sent) VALUES(?,?,?)`, w.track, w.l.TS, w.sent)
			}
			if err != nil {
				return err
			}
		}
		wait = nil
		return nil
	}
	left := map[int64]int64{} // track -> where its listens went
	touched := map[int64]bool{}
	for _, h := range all {
		var l Listen
		if err := json.Unmarshal([]byte(h.sent), &l); err != nil || len(l.Artists) == 0 || l.Track == "" {
			continue
		}
		if h.second && len(wait) > 0 {
			if err := settle(); err != nil {
				return nil, err
			}
		}
		if h.second { // after the others: it does not count again when what it was hidden behind is the same thing
			l.TS, l.Client = h.at, h.client
			if _, _, err := storeListen(tx, l, h.window, h.window > 0); err != nil {
				return nil, err
			}
			continue
		}
		id, err := resolve(tx, l)
		if err != nil {
			return nil, err
		}
		if id == h.track {
			continue
		}
		res, err := tx.Exec(`UPDATE OR IGNORE listens SET track_id=? WHERE track_id=? AND ts=?`, id, h.track, h.ts)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 { // one is there already, which may still have to move itself
			w := waiting{track: id, l: l, sent: h.sent}
			w.l.TS = h.ts
			if err := tx.QueryRow(`DELETE FROM listens WHERE track_id=? AND ts=? RETURNING client,coalesce(duration,0)`, h.track, h.ts).Scan(&w.l.Client, &w.dur); err != nil {
				return nil, err
			}
			wait = append(wait, w)
		}
		left[h.track] = id
		touched[h.track], touched[id] = true, true
	}
	if err := settle(); err != nil {
		return nil, err
	}
	for id := range touched {
		if err := rebuildTrackStats(tx, id); err != nil {
			return nil, err
		}
	}
	for old, now := range left {
		var empty, needed bool
		if err := tx.QueryRow(`SELECT NOT EXISTS (SELECT 1 FROM listens WHERE track_id=?1), EXISTS (SELECT 1 FROM merge_items WHERE kind='track' AND item_id=?1)`, old).Scan(&empty, &needed); err != nil {
			return nil, err
		}
		if !empty {
			continue
		}
		if err := passChanges(tx, old, now); err != nil {
			return nil, err
		}
		if needed { // for a merge; dropEmptied takes it away once that is undone too
			if _, err := tx.Exec(`INSERT OR IGNORE INTO later_credits(kind,item_id,artist_id) VALUES('empty',?,0)`, old); err != nil {
				return nil, err
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE playing SET track_id=? WHERE track_id=?`, now, old); err != nil {
			return nil, err
		}
		gone, err := dropTrack(tx, old)
		if err != nil {
			return nil, err
		}
		images = append(images, gone...)
	}
	for album := range albums {
		if err := execAll(tx, []any{album},
			`INSERT OR IGNORE INTO album_artists(album_id,artist_id,is_primary) SELECT DISTINCT ?1,c.artist_id,0 FROM later_credits c JOIN track_artists x ON x.artist_id=c.artist_id JOIN tracks t ON t.id=x.track_id
			 WHERE c.kind='album' AND c.item_id=?1 AND t.album_id=?1`,
			`DELETE FROM album_artists WHERE album_id=?1 AND artist_id IN (SELECT artist_id FROM later_credits WHERE kind='owner' AND item_id=?1)
			 AND artist_id NOT IN (SELECT x.artist_id FROM track_artists x JOIN tracks t ON t.id=x.track_id WHERE t.album_id=?1)
			 AND EXISTS (SELECT 1 FROM tracks WHERE album_id=?1)`,
			`UPDATE album_artists SET is_primary=1 WHERE album_id=?1 AND NOT EXISTS (SELECT 1 FROM album_artists WHERE album_id=?1 AND is_primary=1)
			 AND artist_id IN (SELECT x.artist_id FROM track_artists x JOIN tracks t ON t.id=x.track_id WHERE t.album_id=?1 AND x.is_primary=1)`); err != nil {
			return nil, err
		}
	}
	return images, nil
}

// dropEmptied removes the tracks sortHeard emptied, once no merge needs them any more.
func dropEmptied(tx *sql.Tx) (images []string, err error) {
	ids, err := column[int64](tx.Query(`SELECT item_id FROM later_credits WHERE kind='empty' AND item_id IN (SELECT id FROM tracks)
		AND item_id NOT IN (SELECT track_id FROM listens) AND item_id NOT IN (SELECT item_id FROM merge_items WHERE kind='track')`))
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		gone, err := dropTrack(tx, id)
		if err != nil {
			return nil, err
		}
		images = append(images, gone...)
	}
	return images, nil
}

// passChanges: what someone changed about track old and its album since the merge goes to the ones made again for
// its listens: a new name, the picture and the links.
func passChanges(tx *sql.Tx, old, now int64) error {
	var from, to int64
	if err := tx.QueryRow(`SELECT (SELECT album_id FROM tracks WHERE id=?),(SELECT album_id FROM tracks WHERE id=?)`, old, now).Scan(&from, &to); err != nil {
		return err
	}
	if err := passName(tx, "track", old, now); err != nil || from == to {
		return err
	}
	var later bool // the album itself is from after the merge too
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM later_credits WHERE kind='owner' AND item_id=?)`, from).Scan(&later); err != nil {
		return err
	}
	if later {
		if err := passName(tx, "album", from, to); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO links(kind,item_id,spotify,tidal,apple_music) SELECT kind,?2,spotify,tidal,apple_music FROM links WHERE kind='album' AND item_id=?1`, from, to); err != nil {
			return err
		}
	}
	res, err := tx.Exec(`UPDATE albums SET image=(SELECT image FROM albums WHERE id=?1) WHERE id=?2 AND coalesce(image,'')=''
		AND EXISTS (SELECT 1 FROM albums a JOIN albums b ON ?3 OR a.title=b.title COLLATE LGFOLD WHERE a.id=?1 AND b.id=?2 AND a.image!='')`, from, to, later)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		_, err = tx.Exec(`INSERT OR IGNORE INTO settings(k,v) SELECT ?,v FROM settings WHERE k=?`, ownPictureKey("album", to), ownPictureKey("album", from))
	}
	return err
}

// passName gives `to` the name someone gave `from`, unless something else there has that name already.
func passName(tx *sql.Tx, kind string, from, to int64) error {
	k := renameKinds[kind]
	var name string
	err := tx.QueryRow(`SELECT x.`+k.col+` FROM `+k.table+` x JOIN aliases a ON a.kind=?3 AND a.item_id=x.id AND a.alias=x.`+k.col+` AND a.source='manual'
		WHERE x.id=?1 AND x.`+k.col+`!=(SELECT `+k.col+` FROM `+k.table+` WHERE id=?2)`, from, to, kind).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	var other int64
	if err := tx.QueryRow(k.clash, Key(name), to).Scan(&other); !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := tx.Exec(`UPDATE `+k.table+` SET `+k.col+`=? WHERE id=?`, name, to); err != nil {
		return err
	}
	return addAlias(tx, kind, to, name, "manual", true)
}

// MergeRow is one line in the list of merges.
type MergeRow struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	At     int64  `json:"at"`
	Name   string `json:"name"`
	Sub    string `json:"sub,omitempty"`
	Image  string `json:"image,omitempty"` // of a track: the cover of its album
	FromID int64  `json:"fromId"`
	Into   string `json:"into"`
	IntoID int64  `json:"intoId"`
	Plays  int    `json:"plays"`
	Albums int    `json:"albums,omitempty"` // merged along with the artists
	// of a track: the album it is on
	AlbumID int64  `json:"albumId,omitempty"`
	Album   string `json:"album,omitempty"`
	Why     string `json:"why,omitempty"`   // why it cannot be undone now
	First   string `json:"first,omitempty"` // the merge that has to be undone first
}

// MergeCount is how many lines Merges has without a limit or a search.
func (s *Store) MergeCount() (n int, err error) {
	return n, s.DB.QueryRow(`SELECT count(*) FROM merges WHERE id=grp`).Scan(&n)
}

// Merges lists what was merged, newest first. into limits it to what went into one item; for an album that includes its tracks.
func (s *Store) Merges(kind string, into int64, q string, limit, offset int) ([]MergeRow, error) {
	rows, err := s.DB.Query(`SELECT m.id,m.kind,m.at,m.from_name,m.sub,
		CASE m.kind WHEN 'track' THEN coalesce(al.image,'') ELSE m.from_image END,m.from_id,
		coalesce(CASE m.kind WHEN 'artist' THEN (SELECT name FROM artists WHERE id=m.into_id) WHEN 'album' THEN (SELECT title FROM albums WHERE id=m.into_id)
			ELSE (SELECT title FROM tracks WHERE id=m.into_id) END, m.into_name),
		m.into_id,m.plays,(SELECT count(*)-1 FROM merges x WHERE x.grp=m.id),coalesce(al.id,0),coalesce(al.title,'')
		FROM merges m LEFT JOIN albums al ON m.kind='track' AND al.id=coalesce((SELECT album_id FROM tracks WHERE id=m.into_id),json_extract(m.data,'$.Kept.tracks[0][2]')) WHERE m.id=m.grp AND (?1=0 OR m.kind=?2 AND m.into_id=?1 OR ?2='album' AND m.kind='track' AND m.into_id IN (SELECT id FROM tracks WHERE album_id=?1)) AND (?3='' OR lgmatch(m.from_name,?3)<9 OR lgmatch(m.into_name,?3)<9)
		ORDER BY m.id DESC LIMIT ?4 OFFSET ?5`, into, kind, typed(q), limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MergeRow{}
	for rows.Next() {
		var m MergeRow
		if err := rows.Scan(&m.ID, &m.Kind, &m.At, &m.Name, &m.Sub, &m.Image, &m.FromID, &m.Into, &m.IntoID, &m.Plays, &m.Albums, &m.AlbumID, &m.Album); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range out {
		why, first, err := undoBlocked(s.DB, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Why = why
		if first > 0 {
			var a, b string
			if err := s.DB.QueryRow(`SELECT from_name,into_name FROM merges WHERE id=?`, first).Scan(&a, &b); err != nil {
				return nil, err
			}
			out[i].First = a + " → " + b
		}
	}
	return out, nil
}

// MergeSide is one of the two in a preview.
type MergeSide struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Sub    string `json:"sub,omitempty"`
	Image  string `json:"image,omitempty"`
	Plays  int    `json:"plays"`
	Albums int    `json:"albums"`
	Tracks int    `json:"tracks"`
	Dur    int    `json:"dur,omitempty"` // tracks: the length in seconds
}

// SharedAlbum is an album both artists have.
type SharedAlbum struct {
	From  int64  `json:"-"`
	Into  int64  `json:"-"`
	Title string `json:"title"`
}

// MergePreview shows both sides before anything happens. For artists Albums are the ones that would be merged along,
// for albums Same is the number of tracks on both. [0] is a into b, [1] is b into a: which one stays can matter.
type MergePreview struct {
	Sides  []MergeSide      `json:"sides"`
	Albums [2][]SharedAlbum `json:"albums"`
	Same   int              `json:"same"`
	Plays  int              `json:"plays"` // listens afterwards: of two at the same second one is shown
	With   [2]int           `json:"with"`  // the same when the albums are merged along
}

func (s *Store) PreviewMerge(kind string, a, b int64) (MergePreview, error) {
	p := MergePreview{Albums: [2][]SharedAlbum{{}, {}}}
	k, ok := mergeTables[kind]
	if !ok || a == b {
		return p, UserError("This is not possible")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	// the only sure way to know the outcome is to do it and take it back
	try := func(from, into int64, along func() ([]SharedAlbum, error)) (plays int, err error) {
		if _, err := tx.Exec(`SAVEPOINT try`); err != nil {
			return 0, err
		}
		if _, err = mergeOne(tx, 0, kind, from, into, false, along); err == nil {
			plays, _, err = mergeFacts(tx, kind, into)
		}
		_, back := tx.Exec(`ROLLBACK TO try`)
		return plays, errors.Join(err, back)
	}
	if p.Plays, err = try(a, b, nil); err != nil {
		return p, err
	}
	for _, id := range []int64{a, b} {
		m := MergeSide{ID: id}
		counts := `(SELECT count(*) FROM album_artists WHERE artist_id=x.id),(SELECT count(*) FROM track_artists WHERE artist_id=x.id)`
		if kind == "album" {
			counts = `0,(SELECT count(*) FROM tracks WHERE album_id=x.id)`
		}
		args := []any{id}
		q := `SELECT x.` + k.name + `,coalesce(x.image,''),` + counts + `,0 FROM ` + k.table + ` x WHERE x.id=?1`
		if kind == "track" { // only with another track on the same album
			q = `SELECT x.title,'',0,0,x.duration FROM tracks x WHERE x.id=?1 AND EXISTS (SELECT 1 FROM tracks a JOIN tracks b ON b.album_id=a.album_id WHERE a.id=?2 AND b.id=?3)`
			args = append(args, a, b)
		}
		err := tx.QueryRow(q, args...).Scan(&m.Name, &m.Image, &m.Albums, &m.Tracks, &m.Dur)
		if errors.Is(err, sql.ErrNoRows) {
			return p, UserError(k.missing)
		}
		if err != nil {
			return p, err
		}
		if m.Plays, m.Sub, err = mergeFacts(tx, kind, id); err != nil {
			return p, err
		}
		p.Sides = append(p.Sides, m)
	}
	if kind == "artist" {
		for i, x := range [2][2]int64{{a, b}, {b, a}} {
			p.With[i] = p.Plays
			shared, err := sharedAlbums(tx, x[0], x[1])
			if err != nil {
				return p, err
			}
			if len(shared) == 0 {
				continue
			}
			p.Albums[i] = shared
			if p.With[i], err = try(x[0], x[1], func() ([]SharedAlbum, error) { return shared, nil }); err != nil {
				return p, err
			}
		}
		return p, nil
	}
	if kind == "track" {
		return p, nil
	}
	titles := map[string]bool{}
	for i, id := range []int64{a, b} {
		names, err := column[string](tx.Query(`SELECT title FROM tracks WHERE album_id=?`, id))
		if err != nil {
			return p, err
		}
		for _, n := range names {
			if i == 0 {
				titles[Key(n)] = true
			} else if titles[Key(n)] {
				p.Same++
			}
		}
	}
	return p, nil
}

// sharedAlbums finds the albums that artist from and artist into both have: the same title, and the same artists
// once the two are one. Compilations are left alone, and so is what someone said is not the same.
func sharedAlbums(tx *sql.Tx, from, into int64) ([]SharedAlbum, error) {
	list := func(artist, other int64) (ids []int64, titles, keys []string, err error) {
		rows, err := tx.Query(`SELECT b.id,b.title,(SELECT group_concat(artist_id) FROM (SELECT artist_id FROM album_artists WHERE album_id=b.id AND artist_id!=?1 ORDER BY artist_id))
			FROM albums b JOIN album_artists x ON x.album_id=b.id WHERE x.artist_id=?1 AND b.various=0
			AND NOT EXISTS (SELECT 1 FROM album_artists WHERE album_id=b.id AND artist_id=?2)
			ORDER BY (SELECT coalesce(sum(s.plays),0) FROM tracks t JOIN track_stats s ON s.track_id=t.id WHERE t.album_id=b.id) DESC, b.id`, artist, other)
		if err != nil {
			return nil, nil, nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var title string
			var with sql.NullString
			if err := rows.Scan(&id, &title, &with); err != nil {
				return nil, nil, nil, err
			}
			ids, titles, keys = append(ids, id), append(titles, title), append(keys, with.String+"\x00"+dupeKey(title))
		}
		return ids, titles, keys, rows.Err()
	}
	apart, err := notDupes(tx, "album")
	if err != nil {
		return nil, err
	}
	kept, _, keys, err := list(into, from)
	if err != nil {
		return nil, err
	}
	have := map[string][]int64{}
	for i, key := range keys {
		if !strings.HasSuffix(key, "\x00") {
			have[key] = append(have[key], kept[i])
		}
	}
	joined := map[int64][]int64{} // what each kept album is by then
	ids, titles, keys, err := list(from, into)
	if err != nil {
		return nil, err
	}
	var out []SharedAlbum
	for i, id := range ids {
		for _, to := range have[keys[i]] {
			if slices.ContainsFunc(append(joined[to], to), func(o int64) bool { return apart[pair(id, o)] }) {
				continue
			}
			joined[to] = append(joined[to], id)
			out = append(out, SharedAlbum{From: id, Into: to, Title: titles[i]})
			break
		}
	}
	return out, nil
}
