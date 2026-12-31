package server

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"playtrail/internal/importers"
	"playtrail/internal/store"
)

func TestOpenExport(t *testing.T) {
	e := newEnv(t)
	e.login()
	get := func(format string) string {
		t.Helper()
		rr := e.do("POST", "/api/v1/export/listens", strings.NewReader(`{"format":"`+format+`"}`), map[string]string{"X-Playtrail": "1"})
		if rr.Code != 200 || !strings.Contains(rr.Header().Get("Content-Disposition"), "."+format) {
			t.Fatalf("%s: %d %s", format, rr.Code, rr.Body)
		}
		return rr.Body.String()
	}
	if got := get("json"); got != "[]\n" {
		t.Fatalf("empty history: %q", got)
	}
	for _, l := range []store.Listen{
		{Artists: []string{"Tyler, The Creator", "Band & Co"}, ArtistMBIDs: []string{"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"},
			Track: `Say "hi", <now>`, Album: "Record", AlbumMBID: "33333333-3333-3333-3333-333333333333", TS: 1700000000, Client: "Plexamp", Duration: 200},
		{Artists: []string{"Solo", "Guest"}, ArtistMBIDs: []string{"", "44444444-4444-4444-4444-444444444444"}, Track: "One\nline", Album: "Other", TS: 1700001000, Client: "Spotify"},
		{Artists: []string{"Solo"}, Track: "No album", TS: 1700002000},
	} {
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	all := func(st *store.Store) (out []string) {
		if err := st.EachListen(context.Background(), func(l store.Listen) error {
			out = append(out, fmt.Sprintf("%+v", l))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// JSON: read back into an empty library, nothing is lost
	js := get("json")
	var list []map[string]any
	if err := json.Unmarshal([]byte(js), &list); err != nil || len(list) != 3 || strings.Count(js, "\n") != 5 {
		t.Fatalf("json: %v\n%s", err, js)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "new.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	imp, _ := importers.Get("listenbrainz")
	if sum, err := importers.Run(st, imp, strings.NewReader(js), nil); err != nil || sum.Added != 3 {
		t.Fatalf("import: %+v %v", sum, err)
	}
	want, got := all(e.st), all(st)
	want[1] = strings.Replace(want[1], "44444444-4444-4444-4444-444444444444", "", 1) // half a list of ids is left out: it would not say whose they are
	want[2] = strings.Replace(want[2], "Client: ", "Client:listenbrainz ", 1)         // no app known: named after the format
	if !slices.Equal(got, want) {
		t.Fatalf("after export and import:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}

	// a short song twice in a row is two listens, also on the way back; the same file again adds nothing
	for _, ts := range []int64{1700003000, 1700003090} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Solo"}, Track: "Short", Album: "Other", TS: ts, Duration: 90}); err != nil {
			t.Fatal(err)
		}
	}
	js = get("json")
	for i, added := range []int{2, 0} {
		if sum, err := importers.Run(st, imp, strings.NewReader(js), nil); err != nil || sum.Added != added || sum.Skipped != 5-added {
			t.Fatalf("repeats, import %d: %+v %v", i+1, sum, err)
		}
	}
	if _, err := e.st.DB.Exec(`DELETE FROM listens WHERE ts>=1700003000`); err != nil {
		t.Fatal(err)
	}

	rows, err := csv.NewReader(strings.NewReader(get("csv"))).ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatalf("csv: %d rows, %v", len(rows), err)
	}
	if !slices.Equal(rows[1], []string{"1700000000", "2023-11-14T22:13:20Z", "Tyler, The Creator · Band & Co", `Say "hi", <now>`, "Record", "Plexamp", "200", "",
		"33333333-3333-3333-3333-333333333333", "11111111-1111-1111-1111-111111111111 22222222-2222-2222-2222-222222222222"}) {
		t.Fatalf("csv row: %q", rows[1])
	}
	if rr := e.do("POST", "/api/v1/export/listens", strings.NewReader(`{"format":"exe"}`), map[string]string{"X-Playtrail": "1"}); rr.Code != 400 {
		t.Fatalf("unknown format: %d", rr.Code)
	}
	if left, _ := filepath.Glob(filepath.Join(e.dir, ".tmp-*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
