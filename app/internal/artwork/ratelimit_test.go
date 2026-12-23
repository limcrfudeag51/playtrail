package artwork

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

type status404 struct{}

func (status404) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Header: http.Header{}, Request: r}, nil
}

// brokenAlbums fails on every album and has no artist pictures.
type brokenAlbums struct{ albums, artists map[string]int }

func (brokenAlbums) ID() string { return "broken" }
func (b brokenAlbums) Find(_ context.Context, kind string, m store.Missing) (string, error) {
	if kind == "album" {
		b.albums[m.Name]++
		return "", errors.New("network down")
	}
	b.artists[m.Name]++
	return "", nil
}

func limitEnv(t *testing.T, albums int, src ...Source) (*store.Store, *Fetcher) {
	t.Helper()
	spotifyGap = 0
	t.Cleanup(func() { spotifyGap = time.Second })
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	for i := range albums {
		if err := st.AddUnplayed(store.Listen{Artists: []string{"Band"}, Track: "Tune", Album: fmt.Sprintf("Album %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	return st, &Fetcher{Store: st, Dir: t.TempDir(), Gate: egress.Open{}, ImageTransport: status404{}, Sources: src, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func wait(t *testing.T, st *store.Store, d time.Duration) {
	t.Helper()
	if _, err := st.DB.Exec(`UPDATE image_tries SET at=at-?`, int64(d/time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestSpotifyPausesAfterTooManyRequests(t *testing.T) {
	searches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"access_token":"tok","expires_in":3600}`)
			return
		}
		searches++
		w.Header().Set("Retry-After", "7200")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	sp := &spotify{ep: Endpoints{SpotifyAPI: srv.URL, SpotifyAuth: srv.URL + "/token"}, hc: srv.Client()}
	st, f := limitEnv(t, 7, sp)

	f.round(t.Context(), 50) // more than 5 albums: a pause must not stop the round
	if searches != 1 {
		t.Fatalf("Spotify must be left alone after a 429, searches: %d", searches)
	}
	for kind, want := range map[string]int{"album": 7, "artist": 1} {
		if m, _ := st.MissingImages(kind, 50); len(m) != 0 {
			t.Fatalf("%s: %d not handled", kind, len(m))
		}
		wait(t, st, 110*time.Minute)
		if m, _ := st.MissingImages(kind, 50); len(m) != 0 {
			t.Fatalf("%s: tried again during the pause", kind)
		}
		wait(t, st, 11*time.Minute)
		if m, _ := st.MissingImages(kind, 50); len(m) != want {
			t.Fatalf("%s: want %d again after the pause, got %d", kind, want, len(m))
		}
		wait(t, st, -121*time.Minute)
	}

	sp.pause = time.Now().Add(-time.Second)
	if _, err := sp.Find(t.Context(), "artist", store.Missing{Name: "Band"}); err == nil || searches != 2 {
		t.Fatalf("Spotify must be asked again after the pause, searches: %d", searches)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC)
	for h, want := range map[string]time.Duration{
		"7131": 7131 * time.Second, "": spotifyPause, "0": spotifyPause, "-5": spotifyPause, "soon": spotifyPause,
		"Wed, 23 Dec 2026 21:00:00 GMT": time.Hour, "Wed, 23 Dec 2026 19:00:00 GMT": spotifyPause,
		"9223372036854775807": maxPause,
	} {
		if got := retryAfter(h, now); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestFailingAlbumsDoNotBlockTheRest(t *testing.T) {
	src := brokenAlbums{map[string]int{}, map[string]int{}}
	st, f := limitEnv(t, 12, src)
	for range 3 {
		if full, _ := f.round(t.Context(), 12); full {
			t.Fatal("a round that stopped on errors must not continue right away")
		}
		wait(t, st, 2*time.Hour) // the failed ones may be tried again
	}
	if len(src.albums) != 12 {
		t.Fatalf("only %d of 12 albums got a turn", len(src.albums))
	}
	if len(src.artists) != 1 {
		t.Fatal("failing albums must not keep artists from being searched")
	}
}

func TestMissingCoverIsNoFailure(t *testing.T) {
	st, f := limitEnv(t, 7, &caa{ep: Endpoints{CAA: "https://caa.example"}})
	if _, err := st.DB.Exec(`UPDATE albums SET mbid='release-'||id`); err != nil {
		t.Fatal(err)
	}
	f.round(t.Context(), 50)
	wait(t, st, 2*time.Hour)
	if m, _ := st.MissingImages("album", 50); len(m) != 0 {
		t.Fatalf("%d albums without a cover are tried again within a week", len(m))
	}
}
