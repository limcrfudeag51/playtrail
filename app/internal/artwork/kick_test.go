package artwork

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"playtrail/internal/store"
)

// slowYears has no pictures for the backlog and takes very long for a release year.
type slowYears struct {
	busy chan struct{}
	pic  chan string
}

func (s *slowYears) ID() string        { return "slow" }
func (s *slowYears) yearsFrom() string { return "slow" }
func (s *slowYears) yearsBusy() bool   { return false }
func (s *slowYears) Find(_ context.Context, kind string, m store.Missing) (string, error) {
	if kind == "album" && m.Name == "New" {
		s.pic <- m.Name
	}
	return "", nil
}
func (s *slowYears) Year(ctx context.Context, m store.Missing) (int, error) {
	select {
	case s.busy <- struct{}{}:
	default:
	}
	sleepCtx(ctx, 30*time.Millisecond)
	return 1999, nil
}

func TestKickGoesBeforeReleaseYears(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	add := func(album string, ts int64) {
		st.AddListen(store.Listen{Artists: []string{"Band"}, Track: album, Album: album, TS: ts})
	}
	for i := range 200 { // 6 seconds of release years
		add("Old "+time.Unix(int64(i), 0).String(), int64(i+1))
	}
	st.DB.Exec(`INSERT INTO image_tries(kind,item_id,at) SELECT 'album',id,? FROM albums`, time.Now().Unix())
	src := &slowYears{busy: make(chan struct{}, 1), pic: make(chan string, 1)}
	f := &Fetcher{Store: st, Dir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Sources: []Source{src}}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { f.Run(stop, time.Hour); close(done) }()
	defer func() { close(stop); <-done }()
	<-src.busy
	add("New", 1000)
	f.Kick()
	select {
	case <-src.pic:
	case <-time.After(2 * time.Second):
		t.Fatal("the new album waits for the release years")
	}
}
