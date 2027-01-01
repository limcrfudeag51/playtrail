package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

type pictureEnv struct {
	*tenv
	album, artist int64
}

func newPictureEnv(t *testing.T) pictureEnv {
	t.Helper()
	e := newEnv(t)
	e.login()
	e.srv.Art = &artwork.Fetcher{Store: e.st, Dir: filepath.Join(e.dir, "images"), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Gate: e.srv}
	for i, l := range []store.Listen{{Track: "A", Album: "Often", Artists: []string{"Band"}}, {Track: "A", Album: "Often", Artists: []string{"Band"}}, {Track: "B", Album: "Once 100%", Artists: []string{"Other"}}} {
		l.TS = int64(1_700_000_000 + i*1000)
		if _, _, err := e.st.AddListen(l); err != nil {
			t.Fatal(err)
		}
	}
	p := pictureEnv{tenv: e}
	e.st.DB.QueryRow(`SELECT id FROM albums WHERE title='Often'`).Scan(&p.album)
	e.st.DB.QueryRow(`SELECT id FROM artists WHERE name='Band'`).Scan(&p.artist)
	return p
}

func (e pictureEnv) list(query string) string {
	e.t.Helper()
	rr := e.do("GET", "/api/v1/images/items?"+query, nil, nil)
	var out struct {
		Items []store.PictureItem
		Total int
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil || rr.Code != 200 {
		e.t.Fatalf("list: %d %s", rr.Code, rr.Body)
	}
	s := fmt.Sprint(out.Total)
	for _, it := range out.Items {
		s += "|" + it.Kind + ":" + it.Title + ":" + it.Sub
	}
	return s
}

func (e pictureEnv) post(kind string, id int64, body string) (code int, image, undo string) {
	rr := e.do("POST", fmt.Sprintf("/api/v1/image/%s/%d", kind, id), strings.NewReader(body), map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"})
	var out struct {
		Image string
		Undo  json.RawMessage
	}
	json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out.Image, string(out.Undo)
}

func (e pictureEnv) upload(id int64) (image, undo string) {
	e.t.Helper()
	rr := upload(e.tenv, fmt.Sprintf("/api/v1/image/album/%d", id), tinyPNG(e.t))
	var out struct {
		Image string
		Undo  json.RawMessage
	}
	if json.Unmarshal(rr.Body.Bytes(), &out); rr.Code != 200 {
		e.t.Fatalf("upload: %d %s", rr.Code, rr.Body)
	}
	return out.Image, string(out.Undo)
}

func (e pictureEnv) onDisk(image string) bool {
	_, err := os.Stat(filepath.Join(e.dir, "images", image[:2], image))
	return err == nil
}

func TestPictureList(t *testing.T) {
	e := newPictureEnv(t)
	for q, want := range map[string]string{
		"":                 "4|artist:Band:|album:Often:Band|album:Once 100%:Other|artist:Other:",
		"limit=1&offset=1": "4|album:Often:Band",
		"q=band":           "2|artist:Band:|album:Often:Band", // an album is also found by its artist
		"q=100%25":         "1|album:Once 100%:Other",         // no wildcards
		"q=nothing":        "0",
	} {
		if got := e.list(q); got != want {
			t.Errorf("%q: got %s, want %s", q, got, want)
		}
	}
	var out struct{ Items []store.PictureItem } // the name under an album links to that artist
	if err := json.Unmarshal(e.do("GET", "/api/v1/images/items?limit=2", nil, nil).Body.Bytes(), &out); err != nil || len(out.Items) != 2 || out.Items[0].ArtistID != 0 || out.Items[1].ArtistID != e.artist {
		t.Errorf("artist of the album: %+v %v, want %d", out.Items, err, e.artist)
	}
	e.upload(e.album)
	if got := e.list("q=often"); got != "0" {
		t.Errorf("has a picture now: %s", got)
	}
	if got := e.list("all&q=often"); got != "1|album:Often:Band" {
		t.Errorf("all: %s", got)
	}
}

func TestPictureUndo(t *testing.T) {
	e := newPictureEnv(t)
	first, undoFirst := e.upload(e.album)
	second, undoSecond := e.upload(e.album)
	if !e.onDisk(first) {
		t.Fatal("the replaced picture is gone, so undo cannot work")
	}
	if code, img, _ := e.post("album", e.album, `{"undo":`+undoSecond+`}`); code != 200 || img != first || e.st.Image("album", e.album) != first {
		t.Fatalf("undo: %d %q", code, img)
	}
	if e.onDisk(second) {
		t.Fatal("the undone picture stays behind")
	}
	if code, _, _ := e.post("album", e.album, `{"undo":`+undoFirst+`}`); code != 200 || e.st.Image("album", e.album) != "" || e.st.PictureDecision("album", e.album) != "" || !strings.Contains(e.list(""), "Often") {
		t.Fatal("back to no picture")
	}
	if code, _, _ := e.post("artist", e.artist, `{"undo":{"image":"`+first+`","now":""}}`); code != 409 {
		t.Fatalf("a picture of another item: %d", code)
	}
}

func TestReplacedPicturesAreDeletedLater(t *testing.T) {
	e := newPictureEnv(t)
	first, _ := e.upload(e.album)
	second, _ := e.upload(e.album)
	e.srv.dropOldPictures(time.Now())
	if !e.onDisk(first) {
		t.Fatal("deleted too soon")
	}
	e.srv.dropOldPictures(time.Now().Add(undoFor + time.Minute))
	if e.onDisk(first) || !e.onDisk(second) {
		t.Fatal("only the replaced picture goes")
	}
}

func TestKeepDrawn(t *testing.T) {
	e := newPictureEnv(t)
	code, _, undo := e.post("album", e.album, `{"keep":true}`)
	if code != 200 || strings.Contains(e.list(""), "Often") {
		t.Fatalf("still in the list: %d", code)
	}
	if a, _ := e.st.CountMissingImages(); a != 1 {
		t.Fatalf("counted %d albums, want 1", a)
	}
	m, err := e.st.MissingFor("album", e.album)
	if err != nil {
		t.Fatal(err)
	}
	if items, _ := e.st.MissingImages("album", 10); len(items) != 1 {
		t.Fatalf("still looked up: %+v", items)
	}
	if set, err := e.st.SetFoundImage("album", m, "found"); set || err != nil {
		t.Fatalf("a search that was under way filled it in: %v %v", set, err)
	}
	if code, _, _ := e.post("album", e.album, `{"undo":`+undo+`}`); code != 200 || !strings.Contains(e.list(""), "Often") {
		t.Fatal("undo")
	}
}

// What someone chose stays, whatever Navidrome or "Check covers" finds.
func TestChosenPictureStays(t *testing.T) {
	e := newPictureEnv(t)
	mine, _ := e.upload(e.album)
	e.srv.Cfg.SubsonicURL = "http://127.0.0.1:1" // would fail loudly in the log only; the choice is checked first
	l := store.Listen{Track: "A", Album: "Often", Artists: []string{"Band"}}
	e.srv.navidromeCover(context.Background(), l, "al-1")
	m, _ := e.st.MissingFor("album", e.album)
	m.Image = mine
	if set, _ := e.st.SetFoundImage("album", m, "found"); set || e.st.Image("album", e.album) != mine {
		t.Fatal("replaced a chosen picture")
	}
	e.st.DB.Exec(`UPDATE tracks SET title='Often' WHERE album_id=?`, e.album)
	if ids, _ := e.st.SuspectAlbums(); len(ids) != 0 {
		t.Fatalf("checked again: %v", ids)
	}
	if err := e.st.ClearImage("album", e.album); err != nil { // its file got lost: then looking it up is fine
		t.Fatal(err)
	}
	m.Image = ""
	if set, _ := e.st.SetFoundImage("album", m, "found"); !set {
		t.Fatal("a lost picture is never replaced")
	}
}

func TestSuggestionsNeedALogin(t *testing.T) {
	e := newPictureEnv(t)
	e.jar = nil
	for _, p := range []string{"images/items", "images/suggested/x", fmt.Sprintf("image/album/%d/suggestions", e.album)} {
		if rr := e.do("GET", "/api/v1/"+p, nil, nil); rr.Code != 401 {
			t.Errorf("%s: %d", p, rr.Code)
		}
	}
}

// An id is used again after a merge, so the decision must not stay behind.
func TestDecisionGoesWithTheItem(t *testing.T) {
	e := newPictureEnv(t)
	e.post("album", e.album, `{"keep":true}`)
	var other int64
	e.st.DB.QueryRow(`SELECT id FROM albums WHERE id!=?`, e.album).Scan(&other)
	if err := e.st.MergeAlbums(e.album, other); err != nil {
		t.Fatal(err)
	}
	if d := e.st.PictureDecision("album", e.album); d != "" {
		t.Fatalf("left behind: %q", d)
	}
}

// An Undo that is still on the screen must not take away what came after it.
func TestStalePictureUndo(t *testing.T) {
	e := newPictureEnv(t)
	first, _ := e.upload(e.album)
	second, undo := e.upload(e.album) // back to first
	third, undoThird := e.upload(e.album)
	if code, _, _ := e.post("album", e.album, `{"undo":`+undo+`}`); code != 409 || e.st.Image("album", e.album) != third || !e.onDisk(third) {
		t.Fatalf("a newer picture went away: %d", code)
	}
	if code, _, _ := e.post("album", e.album, `{"undo":`+undoThird+`}`); code != 200 || e.st.Image("album", e.album) != second {
		t.Fatalf("the last one can be undone: %d", code)
	}
	if code, _, _ := e.post("album", e.album, `{"undo":`+undo+`}`); code != 200 || e.st.Image("album", e.album) != first {
		t.Fatalf("and then the one before: %d", code)
	}
	_, _, keep := e.post("artist", e.artist, `{"keep":true}`)
	if err := e.st.SetImage("artist", e.artist, third); err != nil { // restored from a backup, say
		t.Fatal(err)
	}
	if code, _, _ := e.post("artist", e.artist, `{"undo":`+keep+`}`); code != 409 || e.st.Image("artist", e.artist) != third {
		t.Fatalf("took away a picture: %d", code)
	}
}

// Two items with the same picture that both get another one: both can go back, and the file stays until then.
func TestUndoOfASharedPicture(t *testing.T) {
	e := newPictureEnv(t)
	var other int64
	e.st.DB.QueryRow(`SELECT id FROM albums WHERE id!=?`, e.album).Scan(&other)
	shared, _ := e.upload(e.album)
	if err := e.st.SetImage("album", other, shared); err != nil {
		t.Fatal(err)
	}
	_, undoA := e.upload(e.album)
	_, undoB := e.upload(other)
	e.st.DeleteUnreferencedImage(e.srv.Art.Dir, shared) // what a merge or a found cover does
	if !e.onDisk(shared) {
		t.Fatal("the picture is gone while it can still be put back")
	}
	for id, undo := range map[int64]string{e.album: undoA, other: undoB} {
		if code, _, _ := e.post("album", id, `{"undo":`+undo+`}`); code != 200 || e.st.Image("album", id) != shared {
			t.Fatalf("album %d: %d", id, code)
		}
	}
}

func TestPictureForSomethingThatIsGone(t *testing.T) {
	e := newPictureEnv(t)
	if rr := upload(e.tenv, "/api/v1/image/album/999", tinyPNG(t)); rr.Code != 400 {
		t.Fatalf("%d %s", rr.Code, rr.Body)
	}
	var files []string
	filepath.WalkDir(e.srv.Art.Dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if len(files) > 0 {
		t.Fatal("left behind:", files)
	}
}
