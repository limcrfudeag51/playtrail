package migrate

import (
	"bytes"
	"database/sql"
	"io"
	"os"
	"path/filepath"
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
CREATE TABLE listens(track_id INTEGER, listened_at INTEGER, client TEXT, duration_played INTEGER);
CREATE TABLE api_keys(key TEXT, label TEXT, created_at INTEGER);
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
INSERT INTO listens VALUES(9,1700000000,'Navidrome',200),(9,1700001000,'Navidrome',NULL);
INSERT INTO api_keys VALUES('voorbeeld','Test',1700000000);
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
