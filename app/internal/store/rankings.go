package store

import "database/sql"

// Group listens before looking up artwork or artist credits. Only the closed
// set of projections below is interpolated into SQL.
func rankedSource(kind string) (string, string, string, string) {
	switch kind {
	case "artist":
		return "a.id,a.name", "JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id", "NULL,a.image,NULL", " JOIN artists a ON a.id=s.id"
	case "album":
		return "al.id,al.title", "JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id", albumArtistRefs + ",al.image,NULL", " JOIN albums al ON al.id=s.id"
	case "track":
		return "t.id,t.title", "JOIN tracks t ON t.id=l.track_id", artistRefs + ",al.image,al.id", " JOIN tracks t ON t.id=s.id JOIN albums al ON al.id=t.album_id"
	}
	return "", "", "", ""
}

func grouped(kind string, all bool) (string, string, string) {
	cols, join, fields, lookup := rankedSource(kind)
	if all {
		return "SELECT " + cols + ",sum(l.plays),max(l.last_ts) FROM track_stats l " + join + " GROUP BY 1", fields, lookup
	}
	return "SELECT " + cols + ",count(*),max(l.ts) FROM listens l " + join + " WHERE l.ts>=? AND l.ts<? GROUP BY 1", fields, lookup
}

// PeriodList keeps the original ranking when a name filter narrows the list.
func (s *Store) PeriodList(kind, q, sort string, from int64, limit, offset int) ([]Item, error) {
	if limit < 1 || limit > 200 {
		limit = 60
	}
	source, fields, lookup := grouped(kind, from == 0)
	if fields == "" {
		return nil, sql.ErrNoRows
	}
	order, ok := sortOrders[sort]
	if !ok {
		order = sortOrders["plays"]
	}
	args := []any{}
	if from != 0 {
		args = append(args, from, int64(1<<62))
	}
	filter := ""
	if q = typed(q); q != "" {
		filter = `WHERE id IN (SELECT item_id FROM aliases WHERE kind=? AND lgmatch(key,?)<9)`
		args = append(args, kind, q)
	}
	// Rank before filtering. The same id breaks ties on Start and in the library.
	ordering := order[1] + ",id"
	stmt := `WITH counts(id,title,c,lt) AS (` + source + `),
 ranked AS (SELECT *,row_number() OVER (ORDER BY ` + ordering + `) AS pos FROM counts),
 selected AS (SELECT * FROM ranked ` + filter + ` ORDER BY pos LIMIT ? OFFSET ?)
 SELECT s.id,s.title,` + fields + `,s.c,s.lt,s.pos FROM selected s` + lookup + ` ORDER BY s.pos`
	rows, err := s.DB.Query(stmt, append(args, limit, max(0, offset))...)
	items, err := scanItemRows(rows, err, kind, true)
	if kind == "track" {
		return s.markLovedItems(items, err)
	}
	return items, err
}

// Rankings lists what was played most from from up to to, with how far each moved since the period [prevFrom, prevTo).
func (s *Store) Rankings(kind string, from, to, prevFrom, prevTo int64, limit int) ([]Item, error) {
	items, err := s.TopBetween(kind, from, to, limit, 0)
	if err != nil || from == 0 || len(items) == 0 {
		return items, err
	}
	source, _, _ := grouped(kind, false)
	rows, err := s.DB.Query("WITH counts(id,title,c,lt) AS ("+source+") SELECT id FROM counts ORDER BY c DESC,title,id", prevFrom, prevTo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	wanted := make(map[int64]int, len(items))
	for i, x := range items {
		wanted[x.ID] = i
		items[i].NewEntry = true
	}
	for pos := 0; rows.Next(); pos++ {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if i, ok := wanted[id]; ok {
			items[i].NewEntry = false
			diff := pos - i
			items[i].Shift = &diff
			delete(wanted, id)
			if len(wanted) == 0 {
				break
			}
		}
	}
	return items, rows.Err()
}

// Climbers lists what was played more in one period than in another, the biggest gain first. Something new climbs from zero.
func (s *Store) Climbers(kind string, from, to, thanFrom, thanTo int64, limit int) ([]Item, error) {
	source, fields, lookup := grouped(kind, false)
	if fields == "" {
		return nil, sql.ErrNoRows
	}
	rows, err := s.DB.Query(`WITH counts(id,title,c,lt) AS (`+source+`), was(id,title,c,lt) AS (`+source+`),
 grown AS (SELECT counts.*,counts.c-coalesce(was.c,0) AS up FROM counts LEFT JOIN was ON was.id=counts.id),
 selected AS (SELECT * FROM grown WHERE up>0 ORDER BY up DESC,c DESC,title,id LIMIT ?)
 SELECT s.id,s.title,`+fields+`,s.c,s.lt,s.up FROM selected s`+lookup+` ORDER BY s.up DESC,s.c DESC,s.title,s.id`,
		from, to, thanFrom, thanTo, limit)
	items, err := scanItemRows(rows, err, kind, true)
	for i := range items { // the last column is read as the rank
		items[i].Up, items[i].Rank = items[i].Rank, 0
	}
	if kind == "track" {
		return s.markLovedItems(items, err)
	}
	return items, err
}

func (s *Store) PeriodCounts(from int64) (map[string]int, error) {
	var l, a, al, t int
	err := s.DB.QueryRow(`WITH active AS (SELECT track_id,count(*) n FROM listens WHERE ts>=? GROUP BY track_id)
 SELECT coalesce(sum(n),0),count(*),count(DISTINCT album_id),
 (SELECT count(DISTINCT artist_id) FROM active JOIN track_artists USING(track_id))
 FROM active JOIN tracks ON tracks.id=active.track_id`, from).Scan(&l, &t, &al, &a)
	return map[string]int{"listens": l, "artists": a, "albums": al, "tracks": t}, err
}
