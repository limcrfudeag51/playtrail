package migrate

import (
	"database/sql"
	"fmt"
	"io"
	"strings"
)

type metric struct{ name, srcSQL, dstSQL string }

// One value or a list of rows (joined with ", ") per metric. Same definition on both sides.
var metrics = []metric{
	{"listens total", `SELECT count(*) FROM listens`, `SELECT count(*) FROM listens`},
	{"artists", `SELECT count(*) FROM artists`, `SELECT count(*) FROM artists`},
	{"albums", `SELECT count(*) FROM releases`, `SELECT count(*) FROM albums`},
	{"tracks", `SELECT count(*) FROM tracks`, `SELECT count(*) FROM tracks`},
	{"artist aliases", `SELECT count(*) FROM artist_aliases`, `SELECT count(*) FROM aliases WHERE kind='artist'`},
	{"album aliases", `SELECT count(*) FROM release_aliases`, `SELECT count(*) FROM aliases WHERE kind='album'`},
	{"track aliases", `SELECT count(*) FROM track_aliases`, `SELECT count(*) FROM aliases WHERE kind='track'`},
	{"API keys", `SELECT count(*) FROM api_keys`, `SELECT count(*) FROM tokens`},
	{"first listen (unix)", `SELECT min(listened_at) FROM listens`, `SELECT min(ts) FROM listens`},
	{"last listen (unix)", `SELECT max(listened_at) FROM listens`, `SELECT max(ts) FROM listens`},
	{"sum of all timestamps", `SELECT sum(listened_at) FROM listens`, `SELECT sum(ts) FROM listens`},
	{"listens per year", `SELECT strftime('%Y',listened_at,'unixepoch') y, count(*) FROM listens GROUP BY y ORDER BY y`,
		`SELECT strftime('%Y',ts,'unixepoch') y, count(*) FROM listens GROUP BY y ORDER BY y`},
	{"listens per client", `SELECT lower(client), count(*) FROM listens GROUP BY 1 ORDER BY 1`, `SELECT lower(client), count(*) FROM listens GROUP BY 1 ORDER BY 1`},
	{"top 10 artists", `SELECT a.name, count(*) c FROM listens l JOIN artist_tracks at ON at.track_id=l.track_id JOIN artists_with_name a ON a.id=at.artist_id GROUP BY a.id ORDER BY c DESC, a.name LIMIT 10`,
		`SELECT a.name, count(*) c FROM listens l JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id GROUP BY a.id ORDER BY c DESC, a.name LIMIT 10`},
	{"top 10 tracks", `SELECT t.title, count(*) c FROM listens l JOIN tracks_with_title t ON t.id=l.track_id GROUP BY t.id ORDER BY c DESC, t.title LIMIT 10`,
		`SELECT t.title, count(*) c FROM listens l JOIN tracks t ON t.id=l.track_id GROUP BY t.id ORDER BY c DESC, t.title LIMIT 10`},
	{"top 10 albums", `SELECT r.title, count(*) c FROM listens l JOIN tracks t ON t.id=l.track_id JOIN releases_with_title r ON r.id=t.release_id GROUP BY r.id ORDER BY c DESC, r.title LIMIT 10`,
		`SELECT r.title, count(*) c FROM listens l JOIN tracks t ON t.id=l.track_id JOIN albums r ON r.id=t.album_id GROUP BY r.id ORDER BY c DESC, r.title LIMIT 10`},
}

func run(db *sql.DB, q string) (string, error) {
	rows, err := db.Query(q)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", err
		}
		parts := make([]string, len(cols))
		for i, v := range vals {
			parts[i] = fmt.Sprint(v)
		}
		out = append(out, strings.Join(parts, " = "))
	}
	return strings.Join(out, "; "), rows.Err()
}

// Verify prints a side-by-side report and returns the number of mismatches.
func Verify(src, dst *sql.DB, w io.Writer) (int, error) {
	bad := 0
	for _, m := range metrics {
		a, err := run(src, m.srcSQL)
		if err != nil {
			return bad, fmt.Errorf("%s (old): %w", m.name, err)
		}
		b, err := run(dst, m.dstSQL)
		if err != nil {
			return bad, fmt.Errorf("%s (new): %w", m.name, err)
		}
		mark := "OK "
		if a != b {
			mark, bad = "FAIL", bad+1
		}
		if len(a) > 90 && a == b {
			fmt.Fprintf(w, "[%s] %s\n       %s\n", mark, m.name, a)
		} else if a == b {
			fmt.Fprintf(w, "[%s] %s: %s\n", mark, m.name, a)
		} else {
			fmt.Fprintf(w, "[%s] %s\n   old: %s\n   new: %s\n", mark, m.name, a, b)
		}
	}
	return bad, nil
}
