package importers

import (
	"path/filepath"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func newStore(t *testing.T) *store.Store {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func run(t *testing.T, st *store.Store, id, data string) Summary {
	imp, ok := Get(id)
	if !ok {
		t.Fatalf("importer %s is missing", id)
	}
	sum, err := Run(st, imp, strings.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return sum
}

func TestLastfmCSVIsIdempotent(t *testing.T) {
	st := newStore(t)
	csv := "uts,utc_time,artist,artist_mbid,album,album_mbid,track\n" +
		"1700000000,\"14 Nov 2023, 22:13\",Band,,Record,,Tune A\n" +
		"1700000300,\"14 Nov 2023, 22:18\",Band,,Record,,Tune B\n" +
		"0,,,,,,\n"
	first := run(t, st, "lastfm", csv)
	if first.Added != 2 || first.Invalid != 1 {
		t.Fatalf("first import: %+v", first)
	}
	second := run(t, st, "lastfm", csv)
	if second.Added != 0 || second.Skipped != 2 {
		t.Fatalf("second import must skip everything: %+v", second)
	}
}

func TestListenBrainzExport(t *testing.T) {
	st := newStore(t)
	data := `[{"listened_at":1700000000,"track_metadata":{"artist_name":"Band","track_name":"Tune","release_name":"Record"}}]`
	if s := run(t, st, "listenbrainz", data); s.Added != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestListenBrainzExportWithFloatTimestamp(t *testing.T) {
	st := newStore(t)
	data := `[{"listened_at":1700000000.0,"track_metadata":{"artist_name":"Band","track_name":"Tune","release_name":"Record"}}]`
	if s := run(t, st, "listenbrainz", data); s.Added != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestSpotifySkipsShortPlays(t *testing.T) {
	st := newStore(t)
	data := `[{"ts":"2023-11-14T22:13:20Z","master_metadata_track_name":"Long","master_metadata_album_artist_name":"Band","master_metadata_album_album_name":"Record","ms_played":200000},
	{"ts":"2023-11-14T22:20:00Z","master_metadata_track_name":"Short","master_metadata_album_artist_name":"Band","master_metadata_album_album_name":"Record","ms_played":5000}]`
	if s := run(t, st, "spotify", data); s.Added != 1 {
		t.Fatalf("only the long listen must count: %+v", s)
	}
}

func TestBadFormatGivesError(t *testing.T) {
	imp, _ := Get("spotify")
	if _, err := Run(newStore(t), imp, strings.NewReader("not json")); err == nil {
		t.Fatal("want an error")
	}
}

func TestListenBrainzExportWithBOMAndWhitespace(t *testing.T) {
	st := newStore(t)
	data := "\xEF\xBB\xBF \n\t" + `[{"listened_at":1700000000,"track_metadata":{"artist_name":"Band","track_name":"Tune","release_name":"Record"}}]`
	if s := run(t, st, "listenbrainz", data); s.Added != 1 {
		t.Fatalf("%+v", s)
	}
}

func TestLastfmJSONAndMalojaStreaming(t *testing.T) {
	st := newStore(t)
	lfm := `{"recenttracks":{"@attr":{"page":"1"},"track":[{"artist":{"#text":"Band"},"name":"Tune 1","album":{"#text":"Record"},"date":{"uts":"1700000000"}}]}}`
	if s := run(t, st, "lastfm", lfm); s.Added != 1 {
		t.Fatalf("lastfm json: %+v", s)
	}
	mal := `{"maloja":{"version":"3.0"},"scrobbles":[{"time":1700000500,"duration":210,"track":{"artists":["Band 2"],"title":"Tune 2","album":{"albumtitle":"Record 2"}}}]}`
	if s := run(t, st, "maloja", mal); s.Added != 1 {
		t.Fatalf("maloja: %+v", s)
	}
}

func TestTidalCSV(t *testing.T) {
	st := newStore(t)
	sum := run(t, st, "tidal", "artist_name,track_title,album_title,entry_date,product_type,stream_duration_ms\n"+
		"Band,Tune,Record,2023-11-14T22:13:20Z,TRACK,200000\n"+
		"Band,Clip,,2023-11-14T22:20:00Z,VIDEO,200000\n")
	if sum.Added != 1 {
		t.Fatalf("%+v", sum)
	}
}

func TestListenBrainzImportSplitsByIDs(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	imp, _ := Get("listenbrainz")
	if _, err := Run(st, imp, strings.NewReader(`[{"listened_at":1700000000,"track_metadata":{"artist_name":"North & South","track_name":"Tune","release_name":"Record","additional_info":{"artist_mbids":["n","s"]}}}]`)); err != nil {
		t.Fatal(err)
	}
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM artists WHERE name IN ('North','South')`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d of the 2 artists stored apart", n)
	}
}
