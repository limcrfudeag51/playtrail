package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

type previewed struct {
	Files, Added, Skipped, Kept, Artists, Tracks int
	Left                                         map[string]int
	First, Last                                  int64
	Examples                                     []struct{ Artist, Title, Album string }
	Error                                        string
}

func preview(t *testing.T, e *tenv, source, data string, code int) (p previewed) {
	t.Helper()
	rr := upload(e, "/api/v1/import/"+source+"/preview", []byte(data))
	if rr.Code != code || json.Unmarshal(rr.Body.Bytes(), &p) != nil {
		t.Fatalf("preview: %d %s, want %d", rr.Code, rr.Body, code)
	}
	if m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*")); len(m) != 0 {
		t.Fatalf("left behind: %q", m)
	}
	return p
}

// everything is the whole library as text, to see whether something changed.
func everything(t *testing.T, st *store.Store) string {
	t.Helper()
	var out strings.Builder
	for _, table := range []string{"artists", "albums", "tracks", "track_artists", "aliases", "listens", "heard_too", "settings"} {
		rows, err := st.DB.Query(`SELECT * FROM ` + table + ` ORDER BY 1,2`)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals, ptr := make([]any, len(cols)), make([]any, len(cols))
			for i := range vals {
				ptr[i] = &vals[i]
			}
			if err := rows.Scan(ptr...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&out, table, vals)
		}
		rows.Close()
	}
	return out.String()
}

const spotifyFile = `[
	{"ts":"2023-11-14T10:00:00Z","ms_played":200000,"master_metadata_track_name":"Tune","master_metadata_album_artist_name":"Band","master_metadata_album_album_name":"Record"},
	{"ts":"2023-11-14T11:00:00Z","ms_played":200000,"master_metadata_track_name":"Known","master_metadata_album_artist_name":"North","master_metadata_album_album_name":"Old"},
	{"ts":"2023-11-14T11:01:00Z","ms_played":200000,"master_metadata_track_name":"Known","master_metadata_album_artist_name":"North","master_metadata_album_album_name":"Old"},
	{"ts":"2023-11-15T10:00:00Z","ms_played":200000,"master_metadata_track_name":"Tune","master_metadata_album_artist_name":"Band","master_metadata_album_album_name":"Record"},
	{"ts":"2023-11-15T11:00:00Z","ms_played":9000,"master_metadata_track_name":"Tune","master_metadata_album_artist_name":"Band","master_metadata_album_album_name":"Record"},
	{"ts":"2023-11-15T12:00:00Z","ms_played":200000,"master_metadata_track_name":null,"master_metadata_album_artist_name":null},
	{"ts":"some day","ms_played":200000,"master_metadata_track_name":"Tune","master_metadata_album_artist_name":"Band"}]`

// The preview says exactly what the import then does, and changes nothing itself.
func TestImportPreview(t *testing.T) {
	e := newEnv(t)
	e.login()
	at := time.Date(2023, 11, 14, 11, 0, 0, 0, time.UTC).Unix()
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"North"}, Track: "Known", Album: "Old", TS: at}); err != nil {
		t.Fatal(err)
	}
	before := everything(t, e.st)
	p := preview(t, e, "spotify", spotifyFile, 200)
	if now := everything(t, e.st); now != before {
		t.Fatalf("the preview changed the library:\n%s\nwas\n%s", now, before)
	}
	if p.Files != 1 || p.Added != 2 || p.Skipped != 2 || p.Artists != 1 || p.Tracks != 1 || p.Left["short"] != 1 || p.Left["media"] != 1 || p.Left["incomplete"] != 1 {
		t.Errorf("%+v", p)
	}
	if p.First != at-3600 || p.Last != at+23*3600 || len(p.Examples) != 2 /* each track once */ || p.Examples[0].Artist != "Band" || p.Examples[0].Title != "Tune" || p.Examples[0].Album != "Record" {
		t.Errorf("%+v", p)
	}
	var did struct {
		Added, Skipped int
		Left           map[string]int
	}
	rr := upload(e, "/api/v1/import/spotify", []byte(spotifyFile))
	if json.Unmarshal(rr.Body.Bytes(), &did) != nil || did.Added != p.Added || did.Skipped != p.Skipped || fmt.Sprint(did.Left) != fmt.Sprint(p.Left) {
		t.Errorf("the import did %s, the preview said %+v", rr.Body, p)
	}
	if p = preview(t, e, "spotify", spotifyFile, 200); p.Added != 0 || p.Skipped != 4 || p.Artists != 0 || p.Tracks != 0 {
		t.Errorf("again: %+v", p)
	}
}

func TestImportPreviewOfAWrongFile(t *testing.T) {
	e := newEnv(t)
	e.login()
	before := everything(t, e.st)
	// the first line is fine, the second is not
	if p := preview(t, e, "spotify", spotifyFile[:strings.Index(spotifyFile, "},")+2]+"oops", 422); p.Error == "" || p.Added != 0 {
		t.Errorf("%+v", p)
	}
	preview(t, e, "nothing", "x", 404)
	if everything(t, e.st) != before {
		t.Error("the library changed")
	}
	// what a server that stopped halfway left behind goes away at the next start
	os.MkdirAll(filepath.Join(e.dir, "backups"), 0o755)
	os.WriteFile(filepath.Join(e.dir, "backups", halfCopy+"preview.db-wal"), []byte("x"), 0o600)
	e.srv.Tidy()
	if m, _ := filepath.Glob(filepath.Join(e.dir, "backups", "*")); len(m) != 0 {
		t.Errorf("left behind: %q", m)
	}
}
