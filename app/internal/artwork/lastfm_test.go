package artwork

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

func TestLastFMCovers(t *testing.T) {
	defer func(d time.Duration) { lastfmGap = d }(lastfmGap)
	lastfmGap = 0
	const id = "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("album") {
		case "Harbour One":
			fmt.Fprintf(w, `{"album":{"name":"Harbour One","artist":"Harbour","image":[{"#text":"https://img.example/i/u/34s/%s.png"},{"#text":"https://img.example/i/u/300x300/%s.png"}]}}`, id, id)
		case "No cover":
			fmt.Fprint(w, `{"album":{"image":[{"#text":""},{"#text":""}]}}`)
		case "Grey star":
			fmt.Fprintf(w, `{"album":{"image":[{"#text":"https://img.example/i/u/300x300/%s.png"}]}}`, fmNoCover)
		case "Broken":
			fmt.Fprint(w, `{"error":8}`)
		case "Busy":
			fmt.Fprint(w, `{"error":29}`)
		case "Unknown":
			fmt.Fprint(w, `{"error":6}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	key := ""
	l := &LastFM{URL: srv.URL, HC: srv.Client(), Key: func() string { return key }}
	ctx := egress.With(t.Context(), egress.Open{})
	if usable(ctx, l) {
		t.Error("asked without a key")
	}
	key = "secretkey"
	if !usable(ctx, l) || usable(egress.With(ctx, offGate{"lastfm": true}), l) {
		t.Error("the switch under Privacy does not count")
	}
	find := func(kind, album string) (string, error) {
		return l.Find(ctx, kind, store.Missing{Name: album, Artist: "Harbour"})
	}
	for album, want := range map[string]string{"Harbour One": fmPictures + "770x0/" + id, "No cover": "", "Grey star": "", "Unknown": "", "Not found": ""} {
		if u, err := find("album", album); u != want || err != nil {
			t.Errorf("%s: %q %v, want %q", album, u, err, want)
		}
	}
	if u, err := find("artist", "Harbour One"); u != "" || err != nil {
		t.Errorf("artist: %q %v", u, err)
	}
	if got, err := l.Suggest(ctx, "album", store.Missing{Name: "Harbour One", Artist: "Harbour"}); err != nil || len(got) != 1 || got[0].title != "Harbour One" || got[0].small != fmPictures+"300x300/"+id {
		t.Errorf("suggestions: %+v %v", got, err)
	}
	if _, err := find("album", "Broken"); err == nil {
		t.Error("an error is no miss")
	}
	if _, err := find("album", "Busy"); err == nil {
		t.Error("too many requests is no miss")
	}
	if u, err := find("album", "Harbour One"); u != "" || err == nil {
		t.Errorf("no pause after too many requests: %q %v", u, err)
	}
	srv.Close()
	l.lane = lane{}
	if _, err := find("album", "x"); err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("the log would hold the key: %v", err)
	}
}
