package store

import (
	"cmp"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Recommendations from the listening history alone: nothing leaves the server and nothing is looked up.

const (
	day         = 24 * 3600
	sessionGap  = 30 * 60  // a longer pause starts a new session
	poolSize    = 60       // candidates per list; the page shows a part of them, and others tomorrow
	minTogether = 3        // sessions two artists have to share before that says something
	seedCount   = 40       // artists of now that the "goes with" list starts from
	quietFor    = 60 * day // an artist you still play is no recommendation
)

// Pick is one recommendation: an artist, album or track, and the artist or year it is there for.
type Pick struct {
	ID    int64
	Score float64
	Why   int64
}

// Picks are the candidates per list, best first.
type Picks struct {
	Artists []Pick // often in one session with an artist you play now; Why is that artist
	Albums  []Pick // played a lot, not for half a year
	Deeper  []Pick // hardly played, by an artist you play a lot; Why is that artist
	Season  []Pick // played in these weeks in an earlier year; Why is that year
	Tracks  []Pick // songs played a lot, not for a year
}

// Recommend reads the whole history once.
func (s *Store) Recommend(now time.Time) (*Picks, error) {
	p, ts := &Picks{}, now.Unix()
	var err error
	if p.Artists, err = s.pickArtists(ts); err != nil {
		return nil, err
	}
	// score: many plays count, with less and less for more, and so does how long ago it was
	if p.Albums, err = s.pick(2, `SELECT t.album_id,ln(1+sum(st.plays))*sqrt(min(5.0,(?1-max(st.last_ts))/31557600.0)),0,`+albumOwner+`
		FROM track_stats st JOIN tracks t ON t.id=st.track_id GROUP BY t.album_id
		HAVING sum(st.plays)>=10 AND max(st.last_ts)<?1-182*86400`, ts); err != nil {
		return nil, err
	}
	if p.Tracks, err = s.pick(2, `SELECT track_id,ln(1+plays)*sqrt(min(5.0,(?1-last_ts)/31557600.0)),0,
		(SELECT artist_id FROM track_artists ta WHERE ta.track_id=track_stats.track_id ORDER BY is_primary DESC LIMIT 1) FROM track_stats
		WHERE plays>=8 AND last_ts<?1-365*86400`, ts); err != nil {
		return nil, err
	}
	// an album with one or two known songs is often a single, and a longer title of a better known album is another edition of it
	if p.Deeper, err = s.pick(1, `WITH mine AS (SELECT ta.artist_id a,sum(st.plays) n FROM track_stats st JOIN track_artists ta ON ta.track_id=st.track_id
			GROUP BY 1 HAVING n>=40 AND max(st.last_ts)>?1-365*86400),
		played AS MATERIALIZED (SELECT t.album_id al,count(*) songs,sum(st.plays) n,max(st.last_ts) last FROM track_stats st JOIN tracks t ON t.id=st.track_id GROUP BY 1)
		SELECT p.al,ln(1+max(mine.n))/(1+1.0*p.n/p.songs),mine.a,mine.a FROM mine JOIN album_artists aa ON aa.artist_id=mine.a
		JOIN played p ON p.al=aa.album_id JOIN albums al ON al.id=p.al
		WHERE p.songs>=3 AND p.n<=2*p.songs AND p.last<?1-30*86400
		AND NOT EXISTS (SELECT 1 FROM album_artists oa JOIN albums o ON o.id=oa.album_id JOIN played q ON q.al=o.id
			WHERE oa.artist_id=mine.a AND q.n>p.n AND lower(substr(al.title,1,length(o.title)))=lower(o.title))
		GROUP BY p.al`, ts); err != nil {
		return nil, err
	}
	p.Season, err = s.pickSeason(now)
	return p, err
}

const albumOwner = `(SELECT artist_id FROM album_artists WHERE album_id=t.album_id ORDER BY artist_id LIMIT 1)`

// pick reads (id, score, why, artist) and keeps the best, with at most `each` per artist.
func (s *Store) pick(each int, q string, args ...any) ([]Pick, error) {
	rows, err := s.DB.Query(q+` ORDER BY 2 DESC,1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Pick
	had := map[int64]int{}
	for len(out) < poolSize && rows.Next() {
		var p Pick
		var artist sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Score, &p.Why, &artist); err != nil {
			return nil, err
		}
		if had[artist.Int64] < each {
			had[artist.Int64]++
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// pickSeason takes what was played a week before to a week after this day in earlier years, and not in the last month.
func (s *Store) pickSeason(now time.Time) ([]Pick, error) {
	var first sql.NullInt64
	if err := s.DB.QueryRow(`SELECT min(ts) FROM listens`).Scan(&first); err != nil || !first.Valid {
		return nil, err
	}
	var spans []string
	for y := now.AddDate(-1, 0, 0); y.Unix() > first.Int64; y = y.AddDate(-1, 0, 0) {
		spans = append(spans, fmt.Sprintf(`SELECT %d y,%d a,%d b`, y.Year(), y.Unix()-7*day, y.Unix()+7*day))
	}
	if len(spans) == 0 {
		return nil, nil
	}
	return s.pick(2, `WITH spans AS (`+strings.Join(spans, ` UNION ALL `)+`),
		n AS (SELECT y,t.album_id al,count(*) c FROM spans CROSS JOIN listens l ON l.ts>=a AND l.ts<b JOIN tracks t ON t.id=l.track_id GROUP BY 1,2 HAVING c>=5)
		SELECT al,max(c),y,(SELECT artist_id FROM album_artists WHERE album_id=al ORDER BY artist_id LIMIT 1) FROM n WHERE NOT EXISTS (SELECT 1 FROM tracks t JOIN track_stats st ON st.track_id=t.id WHERE t.album_id=al AND st.last_ts>?-30*86400)
		GROUP BY al`, now.Unix())
}

type sessionArtist struct {
	sessions, recent int
	last             int64
}

// pickArtists looks which artists are played in the same sessions, and takes the ones that go with what is played now but
// were not heard for a while.
func (s *Store) pickArtists(now int64) ([]Pick, error) {
	all, sessions, err := s.sessions(now - 90*day)
	if err != nil {
		return nil, err
	}
	var seeds []int64
	for id, a := range all {
		if a.recent > 0 {
			seeds = append(seeds, id)
		}
	}
	slices.SortFunc(seeds, func(x, y int64) int { return cmp.Or(all[y].recent-all[x].recent, cmp.Compare(x, y)) })
	seeds = seeds[:min(len(seeds), seedCount)]

	type pair struct{ seed, other int64 }
	together := map[pair]int{}
	for _, in := range sessions {
		for _, seed := range in {
			if !slices.Contains(seeds, seed) {
				continue
			}
			for _, other := range in {
				if all[other].last < now-quietFor {
					together[pair{seed, other}]++
				}
			}
		}
	}
	best := map[int64]Pick{}
	strongest := map[int64]float64{}
	for p, n := range together {
		if n < minTogether {
			continue
		}
		seed, other := all[p.seed], all[p.other]
		// how often together against how often at all, times how much the seed is played now
		v := float64(n) / math.Sqrt(float64(seed.sessions)*float64(other.sessions)) * math.Log1p(float64(seed.recent))
		b := best[p.other]
		b.ID, b.Score = p.other, b.Score+v
		if v > strongest[p.other] || v == strongest[p.other] && p.seed < b.Why {
			strongest[p.other], b.Why = v, p.seed
		}
		best[p.other] = b
	}
	out := make([]Pick, 0, len(best))
	for _, b := range best {
		out = append(out, b)
	}
	slices.SortFunc(out, func(x, y Pick) int { return cmp.Or(cmp.Compare(y.Score, x.Score), cmp.Compare(x.ID, y.ID)) })
	return out[:min(len(out), poolSize)], nil
}

// sessions cuts the history into sessions, each the artists played in it. A play after `recent` counts as one of now.
func (s *Store) sessions(recent int64) (map[int64]*sessionArtist, [][]int64, error) {
	rows, err := s.DB.Query(`SELECT l.ts,ta.artist_id FROM listens l JOIN track_artists ta ON ta.track_id=l.track_id AND ta.is_primary=1 ORDER BY l.ts`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	all, out, cur, prev := map[int64]*sessionArtist{}, [][]int64{}, []int64{}, int64(0)
	for rows.Next() {
		var ts, id int64
		if err := rows.Scan(&ts, &id); err != nil {
			return nil, nil, err
		}
		if ts-prev > sessionGap {
			out, cur = append(out, cur), []int64{}
		}
		prev = ts
		a := all[id]
		if a == nil {
			a = &sessionArtist{}
			all[id] = a
		}
		a.last = ts
		if ts > recent {
			a.recent++
		}
		if !slices.Contains(cur, id) {
			cur = append(cur, id)
			a.sessions++
		}
	}
	return all, append(out, cur), rows.Err()
}

func idList(ids []int64) string {
	return strings.Trim(strings.ReplaceAll(fmt.Sprint(ids), " ", ","), "[]")
}

// ItemsByID loads artists, albums or tracks in the order of ids; what no longer exists is left out.
func (s *Store) ItemsByID(kind string, ids []int64) ([]Item, error) {
	if len(ids) == 0 {
		return []Item{}, nil
	}
	in := idList(ids)
	q := map[string]string{
		"artist": `SELECT a.id,a.name,NULL,a.image,NULL,coalesce(sum(st.plays),0),coalesce(max(st.last_ts),0) FROM artists a
			LEFT JOIN track_artists ta ON ta.artist_id=a.id LEFT JOIN track_stats st ON st.track_id=ta.track_id WHERE a.id IN (` + in + `) GROUP BY a.id`,
		"album": `SELECT al.id,al.title,` + albumArtistRefs + `,al.image,NULL,coalesce(sum(st.plays),0),coalesce(max(st.last_ts),0) FROM albums al
			LEFT JOIN tracks t ON t.album_id=al.id LEFT JOIN track_stats st ON st.track_id=t.id WHERE al.id IN (` + in + `) GROUP BY al.id`,
		"track": `SELECT t.id,t.title,` + artistRefs + `,al.image,al.id,coalesce(st.plays,0),coalesce(st.last_ts,0) FROM tracks t
			JOIN albums al ON al.id=t.album_id LEFT JOIN track_stats st ON st.track_id=t.id WHERE t.id IN (` + in + `)`,
	}[kind]
	items, err := s.items(kind, q)
	slices.SortFunc(items, func(a, b Item) int { return slices.Index(ids, a.ID) - slices.Index(ids, b.ID) })
	return items, err
}

// Unknown reports whether an album of this artist is not in the library; without an album, whether the artist is not.
func (s *Store) Unknown(artist, album string) bool {
	var n int
	q, args := `SELECT count(*) FROM aliases WHERE kind='artist' AND key=?`, []any{Key(artist)}
	if album != "" {
		q = `SELECT count(*) FROM aliases ar JOIN album_artists aa ON aa.artist_id=ar.item_id JOIN aliases al ON al.kind='album' AND al.item_id=aa.album_id
			WHERE ar.kind='artist' AND ar.key=? AND al.key=?`
		args = append(args, Key(album))
	}
	err := s.DB.QueryRow(q, args...).Scan(&n)
	return err == nil && n == 0
}

// Unheard reports whether this artist has no song of this title and no album whose title begins with it, or the other way
// around: "Rooftops (Deluxe Edition)" is no other album than "Rooftops".
func (s *Store) Unheard(artist int64, title string) bool {
	var n int
	err := s.DB.QueryRow(`SELECT (SELECT count(*) FROM track_artists ta JOIN aliases x ON x.kind='track' AND x.item_id=ta.track_id WHERE ta.artist_id=?1 AND x.key=?2)
		+(SELECT count(*) FROM album_artists aa JOIN aliases x ON x.kind='album' AND x.item_id=aa.album_id WHERE aa.artist_id=?1
			AND (substr(?2||' ',1,length(x.key)+1)=x.key||' ' OR substr(x.key||' ',1,length(?2)+1)=?2||' '))`, artist, Key(title)).Scan(&n)
	return err == nil && n == 0
}
