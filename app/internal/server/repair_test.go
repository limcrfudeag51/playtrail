package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"playtrail/internal/store"
)

func (e *tenv) add(artist, album, track string, ts int64) int64 {
	e.t.Helper()
	ok, id, err := e.st.AddListen(store.Listen{Artists: []string{artist}, Exact: true, Album: album, Track: track, TS: ts})
	if err != nil || !ok {
		e.t.Fatal(ok, err)
	}
	return id
}

func (e *tenv) idOf(table, name string) (id int64) {
	e.t.Helper()
	col := map[string]string{"artists": "name"}[table]
	if col == "" {
		col = "title"
	}
	if err := e.st.DB.QueryRow(`SELECT id FROM `+table+` WHERE `+col+`=?`, name).Scan(&id); err != nil {
		e.t.Fatal(name, err)
	}
	return id
}

func exists(path ...string) bool {
	_, err := os.Stat(filepath.Join(path...))
	return err == nil
}

func TestSplitKeepsThePictureWithItsCopy(t *testing.T) {
	for _, how := range []string{"chosen from the list", "by hand"} {
		t.Run(how, func(t *testing.T) {
			e, _, _ := curateEnv(t)
			e.add("Rain, Sun", "R", "A", 1000)
			if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Rain", "Sun"}, Exact: true, Album: "S", Track: "B", TS: 2000}); err != nil {
				t.Fatal(err)
			}
			id := e.idOf("artists", "Rain, Sun")
			img, err := e.srv.Art.FromBytes(tinyPNG(t))
			if err != nil {
				t.Fatal(err)
			}
			if err := e.st.SetImage("artist", id, img); err != nil {
				t.Fatal(err)
			}
			path, body := "/api/v1/splits", fmt.Sprintf(`{"items":[{"id":%d,"name":"Rain, Sun"}]}`, id)
			if how == "by hand" {
				path, body = "/api/v1/artists/"+id64(id)+"/split", `{"names":["Rain","Sun"]}`
			}
			if rr := e.do("POST", "/api/v1/artists/"+id64(id)+"/split", strings.NewReader(`{"names":["Rain"]}`), jsonHdr); rr.Code == 200 {
				t.Fatal("split into one name")
			}
			if left, _ := os.ReadDir(filepath.Join(e.dir, "backups")); len(left) > 0 {
				t.Fatal("a split that did not happen leaves a copy:", left)
			}
			if rr := e.do("POST", path, strings.NewReader(body), jsonHdr); rr.Code != 200 {
				t.Fatal(rr.Code, rr.Body)
			}
			copies, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-artist-split-*.db"))
			if len(copies) != 1 {
				t.Fatal("safety copies:", copies)
			}
			if exists(e.dir, "images", img[:2], img) {
				t.Error("the picture is still in the library")
			}
			if files, _ := os.ReadDir(filepath.Join(copies[0]+picturesOf, img[:2], img)); len(files) == 0 {
				t.Error("the picture is not with the copy")
			}
		})
	}
}

// The server can stop at any moment of a restore: the database and the pictures always belong together afterwards.
func TestRestoreThatIsCutOff(t *testing.T) {
	type cut struct{}
	for _, at := range []string{"old pictures moved", "new pictures in place", "restored"} {
		t.Run(at, func(t *testing.T) {
			defer func() { rename = os.Rename }()
			e, id, _ := curateEnv(t)
			if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
				t.Fatal(rr.Code)
			}
			img := e.st.Image("album", id)
			other := newEnv(t)
			other.login()
			other.add("Else", "Else", "Else", 1000)
			zpath, tmp := filepath.Join(t.TempDir(), "in.zip"), t.TempDir()
			if err := os.WriteFile(zpath, backupOf(t, other), 0o600); err != nil {
				t.Fatal(err)
			}
			moves := 0
			rename = func(a, b string) error { // stops the restore right after a move, without any cleaning up
				if moves++; at == "restored" && moves == 3 {
					return errors.New("busy") // as good as stopped: the old pictures are not with their copy yet
				}
				if err := os.Rename(a, b); err != nil {
					return err
				}
				if at == "old pictures moved" && moves == 1 || at == "new pictures in place" && moves == 2 {
					panic(cut{})
				}
				return nil
			}
			func() {
				defer func() {
					if r := recover(); r != nil && r != (any)(cut{}) {
						panic(r)
					}
				}()
				_, _ = e.srv.applyBackup(t.Context(), zpath, tmp)
			}()
			rename = os.Rename
			if err := os.MkdirAll(filepath.Join(e.dir, "images"), 0o755); err != nil { // the server does this first
				t.Fatal(err)
			}
			e.srv.Tidy()
			restored := e.st.Image("album", id) != img
			if restored != (at == "restored") {
				t.Fatal("restored:", restored)
			}
			copies, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-restore-*.db"))
			if restored {
				if len(copies) != 1 || !exists(copies[0]+picturesOf, img[:2], img) {
					t.Error("the old picture is not with the safety copy:", copies)
				}
			} else if !exists(e.dir, "images", img[:2], img) {
				t.Error("the picture of the library is gone")
			}
			if left, _ := filepath.Glob(filepath.Join(e.dir, "images.*")); len(left) > 0 {
				t.Error("left behind:", left)
			}
			if e.st.Setting(restoring, "") != "" {
				t.Error("still busy")
			}
		})
	}
}

func TestOlderBackupKeepsItsCovers(t *testing.T) {
	e, id, _ := curateEnv(t)
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	old := changedBackup(t, backupOf(t, e), `DELETE FROM settings WHERE k='covers_kept_v1' OR k LIKE 'own_picture:%'`)
	if rr := upload(e, "/api/v1/restore", old); rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	if got := e.st.PictureDecision("album", id); got != store.PictureKept {
		t.Fatalf("decision %q: Navidrome can replace this cover", got)
	}
}

func TestRestoreTellsWhichPicturesAreMissing(t *testing.T) {
	e, id, _ := curateEnv(t)
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	whole := backupOf(t, e)
	zr, err := zip.NewReader(bytes.NewReader(whole), int64(len(whole)))
	if err != nil {
		t.Fatal(err)
	}
	var bare bytes.Buffer
	zw := zip.NewWriter(&bare)
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "images/") {
			if err := zw.Copy(f); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	for want, file := range [][]byte{whole, bare.Bytes()} {
		var out struct{ Listens, Missing int }
		rr := upload(e, "/api/v1/restore", file)
		if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &out) != nil || out.Missing != want || out.Listens != 1 {
			t.Fatalf("%d %s, want %d missing", rr.Code, rr.Body, want)
		}
	}
	if e.st.Image("album", id) != "" {
		t.Error("a picture without files is still named")
	}
}

func TestTidyInAFolderWithBrackets(t *testing.T) {
	e := newEnv(t)
	e.srv.Cfg.DataDir = filepath.Join(e.dir, "music [mine]")
	half := filepath.Join(e.srv.Cfg.DataDir, "backups", halfCopy+"preview.db")
	if err := os.MkdirAll(filepath.Dir(half), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(half, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.srv.Tidy()
	if exists(half) {
		t.Fatal("a half copy is left behind")
	}
}

// The list with duplicates is still on the screen while the library was replaced elsewhere: the same numbers are other artists.
func TestOldDuplicatesListMergesNothingElse(t *testing.T) {
	e, _, _ := curateEnv(t)
	a, b := e.add("Rain", "R", "A", 1000), e.add("The Rain", "S", "B", 2000)
	if a == b {
		t.Fatal("one track")
	}
	x, y := e.idOf("artists", "Rain"), e.idOf("artists", "The Rain")
	send := func(names string) (merged, skipped int) {
		t.Helper()
		var out struct{ Merged, Skipped int }
		rr := e.do("POST", "/api/v1/duplicates/merge", strings.NewReader(fmt.Sprintf(`{"kind":"artist","groups":[[%d,%d]]%s}`, x, y, names)), jsonHdr)
		if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &out) != nil {
			t.Fatal(rr.Code, rr.Body)
		}
		return out.Merged, out.Skipped
	}
	if m, s := send(`,"names":[["Wind","The Wind"]]`); m != 0 || s != 1 {
		t.Fatal("merged under other names:", m, s)
	}
	if err := e.st.Rename("artist", y, "Sun"); err != nil {
		t.Fatal(err)
	}
	if m, _ := send(""); m != 0 {
		t.Fatal("merged what is not double")
	}
	if err := e.st.Rename("artist", y, "The Rain"); err != nil {
		t.Fatal(err)
	}
	if m, s := send(`,"names":[["Rain","The Rain"]]`); m != 1 || s != 0 {
		t.Fatal("not merged:", m, s)
	}
}

func TestAppleImportFillsUpADay(t *testing.T) {
	e := newEnv(t)
	e.login()
	noon := time.Date(2023, 11, 14, 12, 0, 0, 0, time.UTC).Unix()
	e.add("Rain", "R", "Intro", noon+180) // exactly where the second play of the file would come
	data := "Track Description,Date Played,Hours,Play Count,Play Duration Milliseconds\nRain - Intro,20231114,12,2,360000\n"
	for _, want := range []int{1, 0} {
		p := preview(t, e, "applemusic", data, 200)
		if rr := upload(e, "/api/v1/import/applemusic", []byte(data)); rr.Code != 200 || p.Added != want || p.Skipped != 2-want {
			t.Fatal(p, rr.Code, rr.Body)
		}
		if n, _ := e.st.Count(0); n != 2 {
			t.Fatalf("%d listens on a day with two", n)
		}
	}
}

func TestPreviewTellsWhatAMergeHides(t *testing.T) {
	e := newEnv(t)
	e.login()
	a, b := e.add("Rain", "Record", "First", 1000), e.add("Rain", "Record", "Intro", 2000)
	m, err := e.st.Merge("track", a, b, store.MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e.add("Rain", "Record", "First", 1700000000)
	data := `[{"listened_at":1700000000,"track_metadata":{"artist_name":"Rain","track_name":"Intro","release_name":"Record"}}]`
	for _, want := range []int{1, 0} {
		p := preview(t, e, "listenbrainz", data, 200)
		rr := upload(e, "/api/v1/import/listenbrainz", []byte(data))
		var got previewed
		if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &got) != nil || p.Added != 0 || p.Kept != want || got.Kept != want {
			t.Fatalf("preview %+v, import %s, want %d kept", p, rr.Body, want)
		}
	}
	if _, _, err := e.st.UndoMerge(m, ""); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.st.Count(0); n != 4 {
		t.Fatalf("%d listens after the undo, want 4", n)
	}
}

func TestUploadCutOffBetweenFilesTellsWhatIsIn(t *testing.T) {
	e := newEnv(t)
	e.login()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	f, _ := mw.CreateFormFile("file", "x.json")
	f.Write([]byte(`[{"listened_at":1700000000,"track_metadata":{"artist_name":"Rain","track_name":"Intro"}}]`))
	mw.CreateFormFile("file", "y.json") // of the second file only the start comes in
	for path, added := range map[string]int{"/preview": 0, "": 1} {
		rr := e.do("POST", "/api/v1/import/listenbrainz"+path, io.MultiReader(bytes.NewReader(b.Bytes()[:b.Len()-20]), iotest.ErrReader(io.ErrUnexpectedEOF)), map[string]string{"X-Playtrail": "1", "Content-Type": mw.FormDataContentType()})
		var out struct {
			Error string
			Added int
		}
		if rr.Code != 422 || json.Unmarshal(rr.Body.Bytes(), &out) != nil || out.Added != added || out.Error == "" {
			t.Errorf("%q: %d %s, want %d added", path, rr.Code, rr.Body, added)
		}
	}
}
