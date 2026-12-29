package server

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
	"playtrail/web"
)

// An imported history was never played while Navidrome was connected; its covers come from there all the same.
func TestLibraryCoverForAlbumsNotPlaying(t *testing.T) {
	const songs = `"song":[{"title":"One","artist":"Singer","album":"Big Mix","albumId":"a2","coverArt":"mix"},{"title":"Tune","artist":"Band","album":"Record","albumId":"a1","coverArt":"rec"}%s]`
	more, status := "", "ok"
	nd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getCoverArt") {
			fmt.Fprint(w, "pic:"+r.URL.Query().Get("id"))
			return
		}
		fmt.Fprintf(w, `{"subsonic-response":{"status":%q,"searchResult3":{"album":[{"name":"Record","artist":"Bänd","coverArt":"al-1"},{"name":"Big Mix","artist":"Various Artists","coverArt":"al-2"}],%s}}}`, status, fmt.Sprintf(songs, more))
	}))
	defer nd.Close()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, Config{DataDir: dir, TZ: time.UTC, SubsonicURL: nd.URL, SubsonicParams: "u=demo&t=x&s=y", AllowLocalAddresses: true}, web.FS(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	lib := s.Libraries()[0]
	if !lib.Connected() {
		t.Fatal("Navidrome is set up")
	}
	for _, c := range []struct {
		m    store.Missing
		want string
	}{
		{store.Missing{Name: "Record", Artist: "Band"}, "al-1"},
		{store.Missing{Name: "Big Mix", Artist: "Singer"}, "mix"}, // a compilation, found by its song
		{store.Missing{Name: "Tune", Artist: "Band", Loose: true}, "rec"},
		{store.Missing{Name: "Tune", Artist: "Band"}, ""},
		{store.Missing{Name: "Record", Artist: "Someone"}, ""},
	} {
		if raw, id, err := lib.Cover(t.Context(), c.m); err != nil || id != c.want || (id != "" && string(raw) != "pic:"+id) {
			t.Errorf("%+v: got %q %q %v, want %q", c.m, id, raw, err, c.want)
		}
	}
	more = `,{"title":"Two","artist":"Singer","album":"Big Mix","albumId":"a3","coverArt":"mix2"}`
	if _, id, _ := lib.Cover(t.Context(), store.Missing{Name: "Big Mix", Artist: "Singer"}); id != "" {
		t.Errorf("two albums with this title: got %q", id)
	}
	status = "failed"
	if _, _, err := lib.Cover(t.Context(), store.Missing{Name: "Record", Artist: "Band"}); err == nil {
		t.Error("a refused login must not count as not found")
	}
}
