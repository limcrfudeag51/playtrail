package server

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"playtrail/internal/store"
)

func TestDuplicatesListAndMerge(t *testing.T) {
	e, _, _ := curateEnv(t)
	for i, tr := range []string{"Bayside - Radio Edit", "Bayside - Radio Edit", "Bayside (Radio Edit)"} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Obskür"}, Album: "Bayside", Track: tr, TS: int64(200 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	get := func() store.Dupes {
		t.Helper()
		rr := e.do("GET", "/api/v1/duplicates", nil, nil)
		var d store.Dupes
		if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &d) != nil || strings.Contains(rr.Body.String(), "null") { // the page counts the lists
			t.Fatalf("list: %d %s", rr.Code, rr.Body)
		}
		return d
	}
	d := get()
	if len(d.Tracks) != 1 || len(d.Tracks[0]) != 2 || d.Tracks[0][0].Name != "Bayside - Radio Edit" {
		t.Fatalf("tracks %+v", d.Tracks)
	}
	keep, gone := d.Tracks[0][0].ID, d.Tracks[0][1].ID
	body := `{"kind":"track","groups":[[` + strconv.FormatInt(keep, 10) + `,` + strconv.FormatInt(gone, 10) + `],[999998,999999]]}`
	if rr := e.do("POST", "/api/v1/duplicates/merge", strings.NewReader(body), nil); rr.Code != 403 {
		t.Fatalf("without the app header a merge must be refused, got %d", rr.Code)
	}
	rr := e.do("POST", "/api/v1/duplicates/merge", strings.NewReader(body), map[string]string{"X-Playtrail": "1"})
	var out struct{ Merged, Skipped int }
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &out) != nil || out.Merged != 1 || out.Skipped != 1 {
		t.Fatalf("merge: %d %s (want 1 merged, the unknown group skipped)", rr.Code, rr.Body)
	}
	if d := get(); len(d.Tracks) != 0 {
		t.Fatalf("still double: %+v", d.Tracks)
	}
	if snaps, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-merge-*.db")); len(snaps) != 1 {
		t.Fatalf("want one safety copy before merging, got %v", snaps)
	}
	if rr := e.do("POST", "/api/v1/duplicates/merge", strings.NewReader(`{"kind":"something","groups":[[1,2]]}`), map[string]string{"X-Playtrail": "1"}); rr.Code != 400 {
		t.Fatalf("unknown kind: %d", rr.Code)
	}
}
