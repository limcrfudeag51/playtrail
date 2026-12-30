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
	var out struct {
		Merged, Skipped int
		Merges          []int64 // what Undo in the message takes back
	}
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &out) != nil || out.Merged != 1 || out.Skipped != 1 || len(out.Merges) != 1 {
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

// Merging from the edit window: the look beforehand, the list, a backup in between, and undoing it.
func TestMergeListAndUndoSurviveABackup(t *testing.T) {
	e, _, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	for i, a := range []string{"Old", "New"} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{a}, Album: "Shared", Track: "Tune", TS: int64(1000 + i)}); err != nil {
			t.Fatal(err)
		}
	}
	id := func(name string) (id int64) {
		e.st.DB.QueryRow(`SELECT id FROM artists WHERE name=?`, name).Scan(&id)
		return id
	}
	from, into := id("Old"), id("New")
	call := func(method, path, body string, want int, out any) {
		t.Helper()
		rr := e.do(method, "/api/v1/"+path, strings.NewReader(body), hdr)
		if rr.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rr.Code, rr.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var look store.MergePreview
	call("GET", "merge/artist?a="+id64(from)+"&b="+id64(into), "", 200, &look)
	if len(look.Sides) != 2 || look.Sides[0].Name != "Old" || len(look.Albums[0]) != 1 {
		t.Fatalf("preview %+v", look)
	}
	call("GET", "merge/artist?a=1&b=1", "", 400, nil)
	var hints []store.MergeSuggestion
	call("GET", "merge/artist/"+id64(from)+"/suggestions", "", 200, &hints)
	if len(hints) != 1 || hints[0].ID != into || hints[0].Why != "tracks" || hints[0].Same != 1 {
		t.Fatalf("suggestions %+v", hints)
	}
	var done struct{ Merge int64 }
	call("POST", "artists/"+id64(from)+"/merge", `{"into":`+id64(into)+`,"albums":true}`, 200, &done)
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Old"}, Album: "Shared", Track: "Tune", TS: 2000}); err != nil {
		t.Fatal(err)
	}
	call("POST", "duplicates/apart", `{"kind":"artist","ids":[1,2]}`, 200, nil)

	backup := append([]byte(nil), e.do("POST", "/api/v1/export", nil, hdr).Body.Bytes()...)
	e.st.DB.Exec(`DELETE FROM merges; DELETE FROM merge_items; DELETE FROM heard_as; DELETE FROM not_dupes`)
	if rr := upload(e, "/api/v1/restore", backup); rr.Code != 200 {
		t.Fatalf("restore: %d %s", rr.Code, rr.Body)
	}
	if apart := 0; e.st.DB.QueryRow(`SELECT count(*) FROM not_dupes`).Scan(&apart) != nil || apart != 1 {
		t.Fatalf("told apart: %d", apart)
	}
	var list struct {
		Items []store.MergeRow
		More  bool
		Total int
	}
	call("GET", "merges?kind=artist&into="+id64(into), "", 200, &list)
	if len(list.Items) != 1 || list.More || list.Items[0].ID != done.Merge || list.Items[0].Albums != 1 {
		t.Fatalf("list %+v", list)
	}
	// the total counts what someone merged, not the albums that came along, and stays the same while searching
	call("GET", "merges?q=nothing-like-it", "", 200, &list)
	if len(list.Items) != 0 || list.Total != 1 {
		t.Fatalf("total while searching %+v", list)
	}
	if rr := e.do("POST", "/api/v1/merges/"+id64(done.Merge)+"/undo", nil, nil); rr.Code != 403 {
		t.Fatalf("without the app header: %d", rr.Code)
	}
	call("POST", "merges/"+id64(done.Merge)+"/undo", "{}", 200, nil)
	call("POST", "merges/"+id64(done.Merge)+"/undo", "{}", 400, nil)
	if call("GET", "merges", "", 200, &list); list.Total != 0 {
		t.Fatalf("total after undoing %+v", list)
	}
	var plays int
	e.st.DB.QueryRow(`SELECT sum(s.plays) FROM track_artists x JOIN track_stats s ON s.track_id=x.track_id WHERE x.artist_id=?`, from).Scan(&plays)
	if plays != 2 || id("Old") != from {
		t.Fatalf("Old has %d listens, want its own and the one from after the merge", plays)
	}
}

// Two tracks on one album that have little in common by name: merge them, find it back under the album, undo it.
func TestMergeTracksOnAnAlbum(t *testing.T) {
	e, _, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	for i, l := range []store.Listen{{Album: "Tools", Track: "Tool 4", Duration: 10}, {Album: "Tools", Track: "Tool 4", Duration: 10}, {Album: "Tools", Track: "Tool 1", Duration: 238}, {Album: "Other", Track: "Else"}} {
		l.Artists, l.TS = []string{"Maker"}, int64(1000+i*300)
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	id := func(q, name string) (id int64) {
		e.st.DB.QueryRow(q, name).Scan(&id)
		return id
	}
	track := func(name string) int64 { return id(`SELECT id FROM tracks WHERE title=?`, name) }
	keep, gone, other, album := track("Tool 4"), track("Tool 1"), track("Else"), id(`SELECT id FROM albums WHERE title=?`, "Tools")
	call := func(method, path, body string, want int, out any) {
		t.Helper()
		rr := e.do(method, "/api/v1/"+path, strings.NewReader(body), hdr)
		if rr.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rr.Code, rr.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rr.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	plays := func(id int64) (n int) {
		e.st.DB.QueryRow(`SELECT count(*) FROM listens WHERE track_id=?`, id).Scan(&n)
		return n
	}
	var look store.MergePreview
	call("GET", "merge/track?a="+id64(keep)+"&b="+id64(gone), "", 200, &look)
	if len(look.Sides) != 2 || look.Sides[0].Plays != 2 || look.Sides[1].Name != "Tool 1" || look.Sides[1].Dur != 238 {
		t.Fatalf("preview %+v", look)
	}
	call("GET", "merge/track?a="+id64(keep)+"&b="+id64(other), "", 400, nil) // another album
	call("POST", "tracks/"+id64(gone)+"/merge", `{"into":`+id64(other)+`}`, 400, nil)
	var done struct{ Merge int64 }
	call("POST", "tracks/"+id64(gone)+"/merge", `{"into":`+id64(keep)+`}`, 200, &done)
	if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Maker"}, Album: "Tools", Track: "Tool 1", TS: 9000}); err != nil {
		t.Fatal(err)
	}
	if n := plays(keep); n != 4 {
		t.Fatalf("%d listens after merging and one more, want 4", n)
	}
	var list struct{ Items []store.MergeRow }
	e.st.DB.Exec(`UPDATE albums SET image='cover.jpg' WHERE id=?`, album)
	call("GET", "merges?kind=album&into="+id64(album), "", 200, &list)
	if len(list.Items) != 1 || list.Items[0].Kind != "track" || list.Items[0].Image != "cover.jpg" || list.Items[0].Name != "Tool 1" || list.Items[0].Into != "Tool 4" {
		t.Fatalf("list %+v", list)
	}
	call("POST", "merges/"+id64(done.Merge)+"/undo", "{}", 200, nil)
	if plays(keep) != 2 || plays(gone) != 2 {
		t.Fatalf("after undo %d and %d listens, want 2 and 2", plays(keep), plays(gone))
	}
}

// The list opens short; "Load more" and undoing further down ask for the number they need.
func TestMergeListComesInParts(t *testing.T) {
	e, _, _ := curateEnv(t)
	for i := range 45 {
		for _, name := range []string{"Old", "New"} {
			if _, _, err := e.st.AddListen(store.Listen{Artists: []string{name + id64(int64(i))}, Track: "Tune " + name, TS: int64(1000 + i*10)}); err != nil {
				t.Fatal(err)
			}
		}
		id := func(name string) (id int64) {
			e.st.DB.QueryRow(`SELECT id FROM artists WHERE name=?`, name+id64(int64(i))).Scan(&id)
			return id
		}
		if _, err := e.st.Merge("artist", id("Old"), id("New"), store.MergeOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		ask   string
		items int
		more  bool
	}{{"", 10, true}, {"?offset=10&limit=30", 30, true}, {"?offset=40&limit=30", 5, false}, {"?limit=45", 45, false}, {"?limit=-3", 1, true}} {
		rr := e.do("GET", "/api/v1/merges"+c.ask, nil, map[string]string{"X-Playtrail": "1"})
		var list struct {
			Items []store.MergeRow
			More  bool
			Total int
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil || len(list.Items) != c.items || list.More != c.more || list.Total != 45 {
			t.Errorf("%q: %d items, more %v, total %d, %v", c.ask, len(list.Items), list.More, list.Total, err)
		}
	}
}
