package artwork

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// halves is a picture with a left and a right colour.
func halves(l, r color.RGBA, quality int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	for y := range 200 {
		for x := range 200 {
			img.SetRGBA(x, y, map[bool]color.RGBA{true: l, false: r}[x < 100])
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: quality}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

type looseSource struct {
	id   string
	give []candidate
	err  error
	slow bool
}

func (l looseSource) ID() string { return l.id }
func (l looseSource) Find(context.Context, string, store.Missing) (string, error) {
	return "", nil
}
func (l looseSource) Suggest(ctx context.Context, _ string, _ store.Missing) ([]candidate, error) {
	if l.slow {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return l.give, l.err
}

type pics struct {
	mu    sync.Mutex
	asked []string
	have  map[string][]byte
}

func (p *pics) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, r.URL.Path)
	b, ok := p.have[r.URL.Path]
	status := 200
	if !ok {
		status = 404
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(b)), Header: http.Header{}, Request: r}, nil
}

func looseFetcher(t *testing.T, gate egress.Gate, sources ...Source) (*Fetcher, *pics, int64) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, _, err := st.AddListen(store.Listen{Track: "Song", Artists: []string{"Band"}, Album: "Record", TS: 1_700_000_000}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := st.DB.QueryRow(`SELECT id FROM albums WHERE title='Record'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	red, blue, green := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}, color.RGBA{0, 200, 0, 255}
	p := &pics{have: map[string][]byte{"/a": halves(red, blue, 90), "/a2": halves(red, blue, 40), "/b": halves(blue, red, 90), "/c": halves(green, blue, 90)}}
	return &Fetcher{Store: st, Dir: filepath.Join(dir, "images"), Sources: sources, Gate: gate, ImageTransport: p, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, p, id
}

func pic(title, artist, path string, px int) candidate {
	return candidate{title: title, artist: artist, full: "https://pictures.example.com" + path, small: "https://pictures.example.com" + path, px: px}
}

func TestSuggest(t *testing.T) {
	moreTime = 50 * time.Millisecond
	defer func() { moreTime = 1500 * time.Millisecond }()
	start := time.Now()
	f, _, id := looseFetcher(t, egress.Open{},
		looseSource{id: "caa", give: []candidate{pic("Other", "Band", "/c", 500), pic("Record", "Band", "/a", 500), pic("Record", "Band", "/missing", 500)}},
		looseSource{id: "deezer", give: []candidate{pic("Record", "Somebody", "/b", 1000), pic("Record (Deluxe Edition)", "Band", "/a2", 1000), pic("Nothing", "Nobody", "/b", 1000)}},
		looseSource{id: "itunes", slow: true})
	all, err := f.Suggest(t.Context(), "album", id)
	got, partly := all.Offers, all.Partly
	if err != nil || !partly {
		t.Fatalf("partly %v, err %v; a slow source must not hold up the others", partly, err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("waited for the slow source")
	}
	var order []string
	for _, o := range got {
		order = append(order, o.Title+"/"+o.Artist+"/"+o.Source)
	}
	// the right one first, once, in its largest version; then the doubtful ones
	if want := "Record/Band/deezer|Record/Somebody/deezer|Other/Band/caa"; strings.Join(order, "|") != want {
		t.Fatalf("got %v", order)
	}
	if !got[0].Sure || got[1].Sure || got[2].Sure {
		t.Fatal("only the first is sure")
	}
	if b, ok := f.Preview(got[0].ID); !ok || http.DetectContentType(b) != "image/jpeg" {
		t.Fatal("no preview")
	}
	if _, err := f.Accept(t.Context(), "album", id+1, got[0].ID); !errors.Is(err, ErrGone) {
		t.Fatalf("a suggestion for another item: %v", err)
	}
	picture, err := f.Accept(t.Context(), "album", id, got[0].ID)
	if err != nil || picture == "" {
		t.Fatalf("accept: %q %v", picture, err)
	}
	f.Replacing()()
	if _, ok := f.Preview(got[0].ID); ok {
		t.Fatal("after a restore the ids mean something else")
	}
}

func TestSuggestAsksNobodySwitchedOff(t *testing.T) {
	f, p, id := looseFetcher(t, offGate{"deezer": true},
		looseSource{id: "deezer", give: []candidate{pic("Record", "Band", "/a", 1000)}}, looseSource{id: "caa", give: []candidate{pic("Record", "Band", "/b", 500)}})
	all, err := f.Suggest(t.Context(), "album", id)
	got := all.Offers
	if err != nil || len(got) != 1 || got[0].Source != "caa" || len(p.asked) != 1 {
		t.Fatalf("got %+v, asked %v, %v", got, p.asked, err)
	}
	f.Gate = offGate{"caa": true}
	if _, err := f.Accept(t.Context(), "album", id, got[0].ID); err == nil {
		t.Fatal("switched off after it was offered")
	}
}

// Suggestions may be doubtful, but the automatic search must not start using them.
func TestSuggestionsAreLooserThanTheSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/album"):
			io.WriteString(w, `{"data":[{"title":"Record","cover_xl":"https://p.example.com/x","cover_medium":"https://p.example.com/m","artist":{"name":"Somebody"}}]}`)
		case strings.HasPrefix(r.URL.Path, "/release-group"):
			io.WriteString(w, `{"release-groups":[{"id":"g1","title":"Record","score":60,"artist-credit":[{"name":"Band"}]}]}`)
		default:
			io.WriteString(w, `{"data":[],"results":[]}`)
		}
	}))
	defer srv.Close()
	m := store.Missing{Name: "Record", Artist: "Band"}
	ctx := egress.To(egress.With(t.Context(), egress.Open{}), "deezer")
	d := &deezer{base: srv.URL, hc: srv.Client()}
	if u, err := d.Find(ctx, "album", m); u != "" || err != nil {
		t.Fatalf("deezer finds %q %v by itself", u, err)
	}
	if c, err := d.Suggest(ctx, "album", m); err != nil || len(c) == 0 || c[0].full == "" || c[0].small == "" {
		t.Fatalf("deezer suggests %+v %v", c, err)
	}
	c := &caa{ep: Endpoints{MusicBrainz: srv.URL, CAA: srv.URL}, hc: srv.Client(), mbs: true}
	if found, err := c.search(ctx, m.Name, m.Artist); len(found) != 0 || err != nil {
		t.Fatalf("a score of 60 is no match: %+v %v", found, err)
	}
	if s, err := c.Suggest(ctx, "album", m); err != nil || len(s) != 1 || !strings.HasSuffix(s[0].full, "/release-group/g1/front-500") {
		t.Fatalf("the archive suggests %+v %v", s, err)
	}
}

func TestRank(t *testing.T) {
	m := store.Missing{Name: "Record", Artist: "Band"}
	for _, c := range []struct {
		title, artist string
		want          int
	}{{"Record", "Band", 0}, {"Record (Live)", "Band", 1}, {"Record", "Else", 2}, {"Hits", "Band", 3}, {"Hits", "Else", -1}} {
		if got := rank("album", m, c.title, c.artist); got != c.want {
			t.Errorf("%s by %s: %d, want %d", c.title, c.artist, got, c.want)
		}
	}
}
