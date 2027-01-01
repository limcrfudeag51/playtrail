// Package store owns the SQLite database: schema, find-or-create and queries.
package store

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS artists (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL, mbid TEXT, image TEXT, koito_id INTEGER UNIQUE);
CREATE TABLE IF NOT EXISTS albums (
  id INTEGER PRIMARY KEY, title TEXT NOT NULL, mbid TEXT, image TEXT, various INTEGER NOT NULL DEFAULT 0, koito_id INTEGER UNIQUE);
CREATE TABLE IF NOT EXISTS tracks (
  id INTEGER PRIMARY KEY, title TEXT NOT NULL, album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
  mbid TEXT, duration INTEGER NOT NULL DEFAULT 0, koito_id INTEGER UNIQUE);
CREATE TABLE IF NOT EXISTS track_artists (
  track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
  artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
  is_primary INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (track_id, artist_id));
CREATE TABLE IF NOT EXISTS album_artists (
  album_id INTEGER NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
  artist_id INTEGER NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
  is_primary INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (album_id, artist_id));
CREATE TABLE IF NOT EXISTS aliases (
  kind TEXT NOT NULL CHECK (kind IN ('artist','album','track')), item_id INTEGER NOT NULL,
  alias TEXT NOT NULL, key TEXT NOT NULL, source TEXT NOT NULL DEFAULT '', is_primary INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (kind, item_id, alias));
CREATE TABLE IF NOT EXISTS listens (
  track_id INTEGER NOT NULL REFERENCES tracks(id) ON DELETE CASCADE, ts INTEGER NOT NULL,
  client TEXT NOT NULL DEFAULT '', duration INTEGER, PRIMARY KEY (track_id, ts)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tokens (
  id INTEGER PRIMARY KEY, hash TEXT NOT NULL UNIQUE, label TEXT NOT NULL DEFAULT '',
  created INTEGER NOT NULL, last_used INTEGER);
CREATE TABLE IF NOT EXISTS sessions (id TEXT PRIMARY KEY, expires INTEGER NOT NULL, created INTEGER NOT NULL DEFAULT 0,
  seen INTEGER NOT NULL DEFAULT 0, device TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS users (name TEXT PRIMARY KEY, hash TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS twofactor (name TEXT PRIMARY KEY, secret TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 0, step INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS recovery_codes (name TEXT NOT NULL, hash TEXT NOT NULL, PRIMARY KEY (name, hash)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS oidc_links (name TEXT PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL, label TEXT NOT NULL DEFAULT '', UNIQUE (issuer, subject));
CREATE TABLE IF NOT EXISTS settings (k TEXT PRIMARY KEY, v TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS links (
  kind TEXT NOT NULL, item_id INTEGER NOT NULL, spotify TEXT NOT NULL DEFAULT '',
  tidal TEXT NOT NULL DEFAULT '', apple_music TEXT NOT NULL DEFAULT '', PRIMARY KEY (kind, item_id));
CREATE TABLE IF NOT EXISTS playing (
  id INTEGER PRIMARY KEY CHECK (id=1),
  track_id INTEGER,
  title TEXT NOT NULL DEFAULT '',
  sub TEXT NOT NULL DEFAULT '',
  album_id INTEGER NOT NULL DEFAULT 0,
  image TEXT NOT NULL DEFAULT '',
  client TEXT NOT NULL DEFAULT '',
  started INTEGER NOT NULL DEFAULT 0,
  expires INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS relay_queue (id INTEGER PRIMARY KEY, body TEXT NOT NULL, tries INTEGER NOT NULL DEFAULT 0, next_try INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS track_stats (
  track_id INTEGER PRIMARY KEY, plays INTEGER NOT NULL, first_ts INTEGER NOT NULL, last_ts INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS image_tries (kind TEXT NOT NULL, item_id INTEGER NOT NULL, at INTEGER NOT NULL, PRIMARY KEY (kind, item_id));
CREATE TABLE IF NOT EXISTS unplayed (track_id INTEGER PRIMARY KEY REFERENCES tracks(id) ON DELETE CASCADE, at INTEGER NOT NULL);
-- want 0: unloved here, and a service has yet to hear or show it
CREATE TABLE IF NOT EXISTS loved (
  artist_key TEXT NOT NULL, title_key TEXT NOT NULL, artist TEXT NOT NULL, title TEXT NOT NULL, at INTEGER NOT NULL,
  want INTEGER NOT NULL DEFAULT 1, PRIMARY KEY (artist_key, title_key)) WITHOUT ROWID;
-- what a service knows of these songs. sent 0: it has yet to be told; seen 1: it had the song when last asked
CREATE TABLE IF NOT EXISTS loved_on (
  service TEXT NOT NULL, artist_key TEXT NOT NULL, title_key TEXT NOT NULL, at INTEGER NOT NULL,
  sent INTEGER NOT NULL DEFAULT 0, seen INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (service, artist_key, title_key)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS i_loved_at ON loved(at);
CREATE TABLE IF NOT EXISTS artist_splits (key TEXT PRIMARY KEY, names TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS merges (
  id INTEGER PRIMARY KEY AUTOINCREMENT, grp INTEGER NOT NULL, at INTEGER NOT NULL, kind TEXT NOT NULL, from_id INTEGER NOT NULL, into_id INTEGER NOT NULL,
  from_name TEXT NOT NULL DEFAULT '', into_name TEXT NOT NULL DEFAULT '', sub TEXT NOT NULL DEFAULT '', plays INTEGER NOT NULL DEFAULT 0,
  from_image TEXT NOT NULL DEFAULT '', into_image TEXT NOT NULL DEFAULT '', data TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS i_merges_grp ON merges(grp);
CREATE TABLE IF NOT EXISTS merge_items (
  merge_id INTEGER NOT NULL, kind TEXT NOT NULL, item_id INTEGER NOT NULL, kept INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (merge_id, kind, item_id)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS i_merge_items ON merge_items(kind, item_id);
CREATE TABLE IF NOT EXISTS heard_as (
  track_id INTEGER NOT NULL, ts INTEGER NOT NULL, sent TEXT NOT NULL, PRIMARY KEY (track_id, ts),
  FOREIGN KEY (track_id, ts) REFERENCES listens(track_id, ts) ON DELETE CASCADE ON UPDATE CASCADE) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS heard_too (
  track_id INTEGER NOT NULL, ts INTEGER NOT NULL, name TEXT NOT NULL, at INTEGER NOT NULL, near INTEGER NOT NULL, client TEXT NOT NULL, sent TEXT NOT NULL,
  PRIMARY KEY (track_id, ts, name, at),
  FOREIGN KEY (track_id, ts) REFERENCES listens(track_id, ts) ON DELETE CASCADE ON UPDATE CASCADE) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS later_credits (kind TEXT NOT NULL, item_id INTEGER NOT NULL, artist_id INTEGER NOT NULL, PRIMARY KEY (kind, item_id, artist_id)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS not_dupes (kind TEXT NOT NULL, a INTEGER NOT NULL, b INTEGER NOT NULL, PRIMARY KEY (kind, a, b)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS album_years (album_id INTEGER PRIMARY KEY REFERENCES albums(id) ON DELETE CASCADE, year INTEGER NOT NULL);
-- left by a test build: a back-up holding a view is refused on restore
DROP VIEW IF EXISTS credits; DROP VIEW IF EXISTS performers; DROP VIEW IF EXISTS album_credits;
CREATE INDEX IF NOT EXISTS i_listens_ts ON listens(ts);
CREATE INDEX IF NOT EXISTS i_tracks_album ON tracks(album_id);
CREATE INDEX IF NOT EXISTS i_ta_artist ON track_artists(artist_id);
CREATE INDEX IF NOT EXISTS i_aa_artist ON album_artists(artist_id);
DROP INDEX IF EXISTS i_alias;
CREATE INDEX IF NOT EXISTS i_alias_item ON aliases(kind, key, item_id);
CREATE INDEX IF NOT EXISTS i_albums_mbid ON albums(mbid) WHERE mbid IS NOT NULL;
CREATE INDEX IF NOT EXISTS i_artists_noimg ON artists(id) WHERE image IS NULL OR image='';
CREATE INDEX IF NOT EXISTS i_albums_noimg ON albums(id) WHERE image IS NULL OR image='';
CREATE UNIQUE INDEX IF NOT EXISTS u_artist_mbid ON artists(mbid) WHERE mbid IS NOT NULL;
CREATE TRIGGER IF NOT EXISTS t_listen_ins AFTER INSERT ON listens BEGIN
  INSERT INTO track_stats(track_id,plays,first_ts,last_ts) VALUES (NEW.track_id,1,NEW.ts,NEW.ts)
  ON CONFLICT(track_id) DO UPDATE SET plays=plays+1, first_ts=MIN(first_ts,NEW.ts), last_ts=MAX(last_ts,NEW.ts);
END;
CREATE TRIGGER IF NOT EXISTS t_listen_del AFTER DELETE ON listens BEGIN
  UPDATE track_stats SET plays=plays-1 WHERE track_id=OLD.track_id;
  DELETE FROM track_stats WHERE track_id=OLD.track_id AND plays<=0;
END;
`

// Store wraps the database handle.
type Store struct {
	DB     *sql.DB
	holdMu sync.Mutex
	holds  int      // backups being written, see HoldImages
	held   []string // pictures to look at after that
}

// Open opens (and migrates) the database at path. WAL + a single writer keep it simple and fast. A transaction takes
// the write lock when it begins and waits for it: one that reads first and writes later would fail at once when
// another wrote in between. Begin a transaction that only reads with ReadOnly, so it does not wait.
func Open(path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_txlock=immediate&_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-32000)&_pragma=temp_store(MEMORY)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	for table, cols := range newColumns {
		if err := ensureColumns(db, table, cols); err != nil {
			return nil, fmt.Errorf("migrate %s: %w", table, err)
		}
	}
	if err := widenHeardToo(db); err != nil {
		return nil, fmt.Errorf("migrate heard_too: %w", err)
	}
	if err := lovedPerService(db); err != nil {
		return nil, fmt.Errorf("migrate loved: %w", err)
	}
	return &Store{DB: db}, nil
}

// widenHeardToo: test builds of 0.6.0-beta.6 kept one listen per name there, not one per name and time.
func widenHeardToo(db *sql.DB) error {
	var made string
	const narrow = "PRIMARY KEY (track_id, ts, name),"
	if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='heard_too'`).Scan(&made); err != nil || !strings.Contains(made, narrow) {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`ALTER TABLE heard_too RENAME TO heard_too_narrow`, strings.Replace(made, narrow, "PRIMARY KEY (track_id, ts, name, at),", 1),
		`INSERT INTO heard_too SELECT * FROM heard_too_narrow`, `UPDATE heard_too SET near=120 WHERE near=1`, `DROP TABLE heard_too_narrow`} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// lovedPerService: loved songs were in step with Last.fm only at first, and kept that in the table itself.
func lovedPerService(db *sql.DB) error {
	var old int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('loved') WHERE name='fm'`).Scan(&old); err != nil || old == 0 {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`INSERT INTO loved_on(service,artist_key,title_key,at,sent,seen) SELECT 'lastfm',artist_key,title_key,at,sent,fm FROM loved WHERE sent=1 OR fm=1`,
		`ALTER TABLE loved DROP COLUMN sent`, `ALTER TABLE loved DROP COLUMN fm`} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// newColumns came later than the table they are in: an older database gets them when it opens.
var newColumns = map[string][][2]string{
	"playing": {{"title", "TEXT NOT NULL DEFAULT ''"}, {"sub", "TEXT NOT NULL DEFAULT ''"}, {"album_id", "INTEGER NOT NULL DEFAULT 0"},
		{"image", "TEXT NOT NULL DEFAULT ''"}, {"client", "TEXT NOT NULL DEFAULT ''"}},
	"sessions": {{"created", "INTEGER NOT NULL DEFAULT 0"}, {"seen", "INTEGER NOT NULL DEFAULT 0"}, {"device", "TEXT NOT NULL DEFAULT ''"}},
}

func ensureColumns(db *sql.DB, table string, want [][2]string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		cols[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, c := range want {
		if !cols[c[0]] {
			if _, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + c[0] + ` ` + c[1]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) Close() error { return s.DB.Close() }

// Setting returns a stored setting or def.
func (s *Store) Setting(k, def string) string {
	var v string
	if err := s.DB.QueryRow(`SELECT v FROM settings WHERE k=?`, k).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(k, v string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}

func (s *Store) DeleteSetting(k string) error {
	_, err := s.DB.Exec(`DELETE FROM settings WHERE k=?`, k)
	return err
}

// Key is the case-insensitive matching key for a name (Unicode-aware, unlike SQLite lower()).
func Key(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
