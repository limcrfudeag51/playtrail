package migrate

import (
	"bytes"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/store"
)

// A made-up Koito database with the tables and views the migration reads.
const koitoFixture = `
CREATE TABLE artists(id INTEGER PRIMARY KEY, musicbrainz_id TEXT, image TEXT);
CREATE TABLE releases(id INTEGER PRIMARY KEY, musicbrainz_id TEXT, image TEXT, various_artists INTEGER NOT NULL DEFAULT 0);
CREATE TABLE tracks(id INTEGER PRIMARY KEY, musicbrainz_id TEXT, release_id INTEGER, duration INTEGER);
CREATE TABLE artist_aliases(artist_id INTEGER, alias TEXT, source TEXT, is_primary INTEGER);
CREATE TABLE release_aliases(release_id INTEGER, alias TEXT, source TEXT, is_primary INTEGER);
CREATE TABLE track_aliases(track_id INTEGER, alias TEXT, source TEXT, is_primary INTEGER);
CREATE TABLE artist_tracks(artist_id INTEGER, track_id INTEGER, is_primary INTEGER);
CREATE TABLE artist_releases(artist_id INTEGER, release_id INTEGER, is_primary INTEGER);
CREATE TABLE listens(track_id INTEGER, listened_at INTEGER, user_id INTEGER, client TEXT, duration_played INTEGER);
CREATE TABLE api_keys(key TEXT, user_id INTEGER, label TEXT, created_at INTEGER);
CREATE TABLE users(id INTEGER PRIMARY KEY, username TEXT);
CREATE VIEW artists_with_name AS SELECT a.id, l.alias AS name FROM artists a JOIN artist_aliases l ON l.artist_id=a.id AND l.is_primary=1;
CREATE VIEW releases_with_title AS SELECT r.id, l.alias AS title FROM releases r JOIN release_aliases l ON l.release_id=r.id AND l.is_primary=1;
CREATE VIEW tracks_with_title AS SELECT t.id, t.release_id, l.alias AS title FROM tracks t JOIN track_aliases l ON l.track_id=t.id AND l.is_primary=1;
INSERT INTO artists VALUES(7,NULL,'abc-cover');
INSERT INTO releases VALUES(8,NULL,NULL,0);
INSERT INTO tracks VALUES(9,NULL,8,200);
INSERT INTO artist_aliases VALUES(7,'Test Band','Canonical',1),(7,'The Test Band','Manual',0);
INSERT INTO release_aliases VALUES(8,'First record','Canonical',1);
INSERT INTO track_aliases VALUES(9,'Tune','Canonical',1);
INSERT INTO artist_tracks VALUES(7,9,1);
INSERT INTO artist_releases VALUES(7,8,1);
INSERT INTO listens(track_id,listened_at,user_id,client,duration_played) VALUES(9,1700000000,1,'Navidrome',200),(9,1700001000,1,'Navidrome',NULL);
INSERT INTO api_keys(key,user_id,label,created_at) VALUES('voorbeeld',1,'Test',1700000000);
INSERT INTO users VALUES(1,'voorbeeld');`

func koitoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "koito.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(koitoFixture); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(dir, "image_cache", "ab", "abc-cover")
	if err := os.MkdirAll(img, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(img, "source.webp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// koitoExec changes the made-up Koito database before a test migrates it.
func koitoExec(t *testing.T, dir, q string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "koito.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	data := t.TempDir()
	st, err := store.Open(filepath.Join(data, "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, data
}

func TestMigrationMatchesSourceAndIsRepeatable(t *testing.T) {
	dir, data := koitoDir(t), t.TempDir()
	st, err := store.Open(filepath.Join(data, "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	first, err := FromKoito(st, dir, data)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Result{Artists: 1, Albums: 1, Tracks: 1, Listens: 2, Tokens: 1, Images: 1}); first != want {
		t.Fatalf("first run: %+v, want %+v", first, want)
	}
	second, err := FromKoito(st, dir, data)
	if err != nil {
		t.Fatal(err)
	}
	if second.Listens != 0 || second.Tokens != 0 || second.Images != 0 {
		t.Fatalf("not repeatable: %+v", second)
	}
	src, closeSrc, err := OpenSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSrc()
	var out bytes.Buffer
	if bad, err := Verify(src, st.DB, &out); err != nil || bad != 0 {
		t.Fatalf("verify: differences=%d err=%v\n%s", bad, err, out.String())
	}
	if _, err := st.DB.Exec(`DELETE FROM listens WHERE ts=1700001000`); err != nil {
		t.Fatal(err)
	}
	if bad, _ := Verify(src, st.DB, io.Discard); bad == 0 {
		t.Fatal("a missing listen must give a difference")
	}
}

// Koito databases without a duration_played column, as Koito's own schema makes them (issue #6).
func TestMigrationOfAnOldKoitoWithoutDurations(t *testing.T) {
	dir, data := koitoDir(t), t.TempDir()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "koito.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE listens DROP COLUMN duration_played`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	st, err := store.Open(filepath.Join(data, "playtrail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	res, err := FromKoito(st, dir, data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Listens != 2 {
		t.Fatalf("listens = %d, want 2", res.Listens)
	}
	var withDuration int
	st.DB.QueryRow(`SELECT COUNT(*) FROM listens WHERE duration IS NOT NULL`).Scan(&withDuration)
	if withDuration != 0 {
		t.Fatalf("%d listens got a duration out of nowhere", withDuration)
	}
}

// Two people in one Koito: their listens and keys must not end up in one Playtrail account.
func TestMigrationStopsWithMoreThanOneKoitoUser(t *testing.T) {
	dir := koitoDir(t)
	koitoExec(t, dir, `INSERT INTO users VALUES(2,'tweede'); INSERT INTO listens(track_id,listened_at,user_id,client) VALUES(9,1700002000,2,'Navidrome')`)
	st, data := openStore(t)
	if _, err := FromKoito(st, dir, data); err == nil || !strings.Contains(err.Error(), "2 users") {
		t.Fatalf("err = %v, want a clear stop for 2 users", err)
	}
	var n int
	st.DB.QueryRow(`SELECT COUNT(*) FROM listens`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d listens were copied before stopping", n)
	}
	// a second account without listens or keys is harmless
	koitoExec(t, dir, `DELETE FROM listens WHERE user_id=2`)
	if _, err := FromKoito(st, dir, data); err != nil {
		t.Fatalf("an unused second account blocked the migration: %v", err)
	}
}

// Someone who tried Playtrail first already has artists with a MusicBrainz ID.
func TestMigrationIntoAPlaytrailThatHasTheSameArtist(t *testing.T) {
	dir := koitoDir(t)
	koitoExec(t, dir, `UPDATE artists SET musicbrainz_id='mbid-1234' WHERE id=7`)
	st, data := openStore(t)
	if _, err := st.DB.Exec(`INSERT INTO artists(name,mbid,image) VALUES('Test Band','mbid-1234','own-photo')`); err != nil {
		t.Fatal(err)
	}
	if _, err := FromKoito(st, dir, data); err != nil {
		t.Fatal(err)
	}
	var n int
	var img string
	st.DB.QueryRow(`SELECT COUNT(*), max(image) FROM artists WHERE mbid='mbid-1234'`).Scan(&n, &img)
	if n != 1 || img != "abc-cover" {
		t.Fatalf("artists with the mbid = %d (image %q), want the existing one linked, with Koito's picture", n, img)
	}
}

// Koito's schema forbids NULL here, but a converted or hand-edited database may still have it.
func TestMigrationToleratesEmptyValues(t *testing.T) {
	dir := koitoDir(t)
	koitoExec(t, dir, `UPDATE listens SET client=NULL; UPDATE api_keys SET label=NULL; UPDATE tracks SET duration=NULL; UPDATE artist_aliases SET source=NULL`)
	st, data := openStore(t)
	res, err := FromKoito(st, dir, data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Listens != 2 || res.Tokens != 1 {
		t.Fatalf("%+v", res)
	}
}
