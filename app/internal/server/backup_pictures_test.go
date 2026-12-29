package server

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/importers"
	"playtrail/internal/store"
)

func TestSafetyCopyKeepsItsPictures(t *testing.T) {
	e, id, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	was := e.st.Image("album", id)
	blank := newEnv(t)
	blank.login()
	if rr := upload(e, "/api/v1/restore", blank.do("POST", "/api/v1/export", nil, hdr).Body.Bytes()); rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	copies, _ := filepath.Glob(filepath.Join(e.dir, "backups", "before-restore-*.db"))
	if len(copies) != 1 {
		t.Fatal(copies)
	}
	if _, err := os.Stat(filepath.Join(copies[0]+picturesOf, was[:2], was)); err != nil {
		t.Fatal("the picture of before the restore is gone:", err)
	}
	if left, _ := filepath.Glob(filepath.Join(e.dir, beforeImages+"*")); len(left) > 0 {
		t.Fatal("left behind:", left)
	}
	e.srv.tidyCopies(time.Now().Add(keepFor + time.Hour))
	if left, _ := os.ReadDir(filepath.Join(e.dir, "backups")); len(left) > 0 {
		t.Fatal("the pictures must go away with their copy:", left)
	}
}

func TestBackupThatCannotBeRestoredIsNotMade(t *testing.T) {
	defer func(n int) { maxZipFiles = n }(maxZipFiles)
	e, id, _ := curateEnv(t)
	hdr := map[string]string{"X-Playtrail": "1", "Content-Type": "application/json"}
	if rr := upload(e, "/api/v1/image/album/"+id64(id), tinyPNG(t)); rr.Code != 200 {
		t.Fatal(rr.Code)
	}
	files := 2
	filepath.WalkDir(filepath.Join(e.dir, "images"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files++
		}
		return nil
	})
	maxZipFiles = files
	rr := e.do("POST", "/api/v1/export", nil, hdr)
	if rr.Code != 200 {
		t.Fatal(rr.Code, rr.Body)
	}
	if rr := upload(e, "/api/v1/restore", rr.Body.Bytes()); rr.Code != 200 {
		t.Fatalf("what can be exported can be restored: %d %s", rr.Code, rr.Body)
	}
	maxZipFiles = files - 1
	if rr := e.do("POST", "/api/v1/export", nil, hdr); rr.Code != 422 || strings.HasPrefix(rr.Body.String(), "PK") {
		t.Fatalf("one too many: %d", rr.Code)
	}
}

func TestNavidromeLeavesChosenCovers(t *testing.T) {
	for _, how := range []string{"merged", "from before"} {
		e, _, _ := curateEnv(t)
		s := e.srv
		s.Cfg.SubsonicURL, s.Cfg.SubsonicParams = "https://mock.invalid", "u=mock"
		s.own = &http.Client{Transport: coverFixture(tinyPNG(t))}
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{"Gorillaz, De La Soul"}, Album: "Other", Track: "Song", TS: 500}); err != nil {
			t.Fatal(err)
		}
		if rr := upload(e, "/api/v1/image/album/1", tinyPNG(t)); rr.Code != 200 {
			t.Fatal(rr.Code)
		}
		img, album := e.st.Image("album", 1), int64(1)
		l := store.Listen{Artists: []string{"Gorillaz, De La Soul"}, Album: "Record", Track: "Tune"}
		if how == "merged" {
			if _, err := e.st.Merge("album", 1, 2, store.MergeOptions{}); err != nil {
				t.Fatal(err)
			}
			album, l.Album, l.Track = 2, "Other", "Song"
		} else {
			e.st.DecidePicture("album", 1, "")
			if err := e.st.KeepCovers(); err != nil {
				t.Fatal(err)
			}
		}
		s.navidromeCover(t.Context(), l, "different")
		if img == "" || e.st.Image("album", album) != img {
			t.Errorf("%s: the cover was replaced", how)
		}
	}
}

func TestNavidromePrefersTheSameArtist(t *testing.T) {
	var found navFound
	found.Album = append(found.Album, struct{ Name, Artist, CoverArt string }{"Home", "Nova", "solo"}, struct{ Name, Artist, CoverArt string }{"Home", "Nova, The Archer", "pair"})
	for artist, want := range map[string]string{"Nova, The Archer": "pair", "Nova": "solo"} {
		if got := albumCoverID(store.Missing{Name: "Home", Artist: artist}, found); got != want {
			t.Errorf("%s: %s", artist, got)
		}
	}
}

func TestListenBrainzImportKeepsNamedArtists(t *testing.T) {
	e := newEnv(t)
	for i, a := range []string{"Sol", "Nova"} {
		if _, _, err := e.st.AddListen(store.Listen{Artists: []string{a}, Album: a, Track: a, TS: int64(1000 + i*500)}); err != nil {
			t.Fatal(err)
		}
	}
	im, _ := importers.Get("listenbrainz")
	if _, err := importers.Run(e.st, im, bytes.NewBufferString(`[{"listened_at":1700000000,"track_metadata":{"artist_name":"Sol, Nova, Guest","track_name":"Night","release_name":"Night","additional_info":{"artist_names":["Sol, Nova","Guest"]}}}]`), nil); err != nil {
		t.Fatal(err)
	}
	rows, err := e.st.Recent(1, 0, 0)
	if err != nil || len(rows) != 1 || len(rows[0].Ar) != 2 || rows[0].Ar[0].Title != "Sol, Nova" {
		t.Fatalf("%+v %v", rows, err)
	}
}
