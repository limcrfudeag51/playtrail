package artwork

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// yearSource is a source that also knows when an album first came out (0 when it does not).
type yearSource interface {
	Year(ctx context.Context, m store.Missing) (int, error)
	yearsFrom() string // the service that knows, "" when it may not be asked
}

func (c *caa) yearsFrom() string {
	if !c.mbs {
		return ""
	}
	return "musicbrainz"
}

func (i *itunes) yearsFrom() string { return i.ID() }

// Year: the first release of the album's release group, so a remaster counts from the original.
func (c *caa) Year(ctx context.Context, m store.Missing) (int, error) {
	if m.MBID != "" {
		var r struct {
			Date string `json:"date"`
			RG   struct {
				Date string `json:"first-release-date"`
			} `json:"release-group"`
		}
		err := c.mb(ctx, "/release/"+url.PathEscape(m.MBID)+"?inc=release-groups&fmt=json", &r)
		if err == nil {
			if y := yearOf(r.RG.Date); y > 0 {
				return y, nil
			}
			if y := yearOf(r.Date); y > 0 {
				return y, nil
			}
		} else if !strings.Contains(err.Error(), "status 404") { // an unknown mbid: search by name instead
			return 0, err
		}
	}
	if m.Artist == "" {
		return 0, nil
	}
	_, date, err := c.releaseGroup(ctx, bare(m.Name), m.Artist)
	return yearOf(date), err
}

// Year: the release date Apple lists for the album.
func (i *itunes) Year(ctx context.Context, m store.Missing) (int, error) {
	h, err := i.album(ctx, m)
	if err != nil || h == nil {
		return 0, err
	}
	return yearOf(h.Released), nil
}

// bare drops "(Deluxe Edition)", " - Single" and the like, so a search finds the album itself.
func bare(title string) string {
	if b := strings.TrimSpace(noise.ReplaceAllString(title, "")); b != "" {
		return b
	}
	return title
}

// yearOf reads the year from a date like "1977-02-04" or "2021-05-07T07:00:00Z"; 0 when there is none.
func yearOf(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil || y < 1900 || y > time.Now().Year()+1 {
		return 0
	}
	return y
}

// gate spaces out the calls to one service.
type gate struct {
	mu   sync.Mutex
	next time.Time
}

// wait blocks until the next call may go out (false when ctx ends first), and books the slot after it.
func (g *gate) wait(ctx context.Context, gap time.Duration) bool {
	g.mu.Lock()
	d := time.Until(g.next)
	g.next = time.Now().Add(max(d, 0) + gap)
	g.mu.Unlock()
	return sleepCtx(ctx, d)
}

// yearRound looks up the release year of up to limit albums. It reports whether the batch was full
// (so there is probably more to do) and how many years were found. When a source failed and none found
// a year, the album stays open for a later round instead of being settled as unknown.
func (f *Fetcher) yearRound(ctx context.Context, limit int) (full bool, found int) {
	// MusicBrainz (caa) last: it often answers "too busy", so it only gets the albums the others don't know
	var srcs, last []yearSource
	ctx = f.pin(ctx)
	for _, s := range f.Sources {
		if y, ok := s.(yearSource); !ok || y.yearsFrom() == "" || egress.Off(ctx, y.yearsFrom()) {
			continue
		} else if s.ID() == "caa" {
			last = append(last, y)
		} else {
			srcs = append(srcs, y)
		}
	}
	srcs = append(srcs, last...)
	if len(srcs) == 0 {
		return false, 0
	}
	items, err := f.Store.MissingYears(limit)
	if err != nil {
		f.Log.Error("listing albums without a release year failed", "err", err)
		return false, 0
	}
	defer func() {
		if len(items) > 0 {
			f.Log.Info("release year round done", "tried", len(items), "found", found)
		}
		if found > 0 && f.OnSaved != nil {
			f.OnSaved() // once per round, so pages don't reload for every album
		}
	}()
	errStreak := 0
	for _, m := range items {
		if f.kicked() { // a new picture goes first; the years continue after it
			return false, found
		}
		year, failed, paused := f.findYear(ctx, srcs, m)
		if ctx.Err() != nil {
			return false, found
		}
		if year == 0 && paused { // without MusicBrainz no album can be settled as unknown: wait for the pause to end
			f.Log.Info("MusicBrainz is busy, release years continue in a few minutes")
			return false, found
		}
		if year == 0 && failed {
			if errStreak++; errStreak >= 5 {
				f.Log.Warn("sources return errors, release years stop this round")
				return false, found
			}
			continue
		}
		errStreak = 0
		if !f.same("album", m) {
			continue
		}
		f.mu.RLock()
		if f.stale(ctx) {
			f.mu.RUnlock()
			return false, found
		}
		err := f.Store.SetAlbumYear(m.ID, year)
		f.mu.RUnlock()
		if err != nil {
			f.Log.Error("saving release year failed", "err", err)
			return false, found
		}
		if year > 0 {
			found++
		}
	}
	return len(items) >= limit, found
}

func (f *Fetcher) findYear(ctx context.Context, srcs []yearSource, m store.Missing) (year int, failed, paused bool) {
	for _, s := range srcs {
		y, err := s.Year(egress.To(ctx, s.yearsFrom()), m)
		if err != nil {
			failed, paused = true, paused || errors.Is(err, errPaused)
			if !errors.Is(err, errPaused) && ctx.Err() == nil {
				f.Log.Warn("release year lookup failed", "album", m.Name, "artist", m.Artist, "err", err)
			}
			continue
		}
		if y > 0 {
			return y, false, false
		}
	}
	return 0, failed, paused
}
