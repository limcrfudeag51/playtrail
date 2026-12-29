package artwork

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// yearSource is a source that also knows when an album first came out (0 when it does not).
type yearSource interface {
	Year(ctx context.Context, m store.Missing) (int, error)
	yearsFrom() string // the service that knows, "" when it may not be asked
	yearsBusy() bool   // that service is left alone for a while
}

// yearMiss is what is known about an album whose year is still open. It is kept in memory only: after a restart everyone is asked again.
type yearMiss struct {
	name, artist string          // ids are used again
	none         map[string]bool // the services that answered that they do not know
	wait         time.Time       // a service failed on this album: the others go first
}

func (c *caa) yearsFrom() string {
	if !c.mbs {
		return ""
	}
	return "musicbrainz"
}

func (c *caa) yearsBusy() bool { return c.lane.paused() != nil }

func (i *itunes) yearsFrom() string { return i.ID() }

func (i *itunes) yearsBusy() bool { return i.lane.paused() != nil }

// Year: the first release of the album's release group, so a remaster counts from the original.
func (c *caa) Year(ctx context.Context, m store.Missing) (int, error) {
	if m.MBID != "" {
		g, date, err := c.release(ctx, m.MBID)
		if err != nil {
			return 0, err
		}
		if y := yearOf(g.Date); y > 0 {
			return y, nil
		}
		if y := yearOf(date); y > 0 {
			return y, nil
		}
	}
	if m.Artist == "" { // otherwise, or with an unknown mbid: search by name
		return 0, nil
	}
	found, err := c.search(ctx, bare(m.Name), m.Artist)
	if err != nil || len(found) == 0 {
		return 0, err
	}
	return yearOf(found[0].Date), nil
}

// Year: the release date Apple lists for the album.
func (i *itunes) Year(ctx context.Context, m store.Missing) (int, error) {
	h, err := i.album(ctx, m)
	if err != nil || h == nil {
		return 0, err
	}
	return yearOf(h.Released), nil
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

// yearRound looks up the release year of up to limit albums. It reports whether the batch was full
// (so there is probably more to do) and how many years were found. An album is only settled as unknown when every
// source answered. While one of them is busy or fails the album stays open, and the round goes on with other albums:
// what a source did not know is remembered, so it is not asked the same thing every minute.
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
	if len(srcs) == 0 || !slices.ContainsFunc(srcs, func(s yearSource) bool { return !s.yearsBusy() }) {
		return false, 0
	}
	items, err := f.Store.MissingYears(limit + len(f.yearMisses)) // room for the ones that have to wait
	if err != nil {
		f.Log.Error("listing albums without a release year failed", "err", err)
		return false, 0
	}
	items = slices.DeleteFunc(items, func(m store.Missing) bool { return !f.yearTurn(srcs, m) })
	items = items[:min(len(items), limit)]
	tried, open := 0, 0
	defer func() {
		if tried > 0 {
			f.Log.Info("release year round done", "tried", tried, "found", found, "open", open)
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
		if !f.yearTurn(srcs, m) { // a source became busy during this round
			continue
		}
		tried++
		year, settled, failed := f.findYear(ctx, srcs, m)
		if ctx.Err() != nil {
			return false, found
		}
		if !settled {
			open++
			if !failed {
				errStreak = 0
			} else if errStreak++; errStreak >= 5 {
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
		delete(f.yearMisses, m.ID)
		if year > 0 {
			found++
		}
	}
	return len(items) >= limit, found
}

// yearMiss returns what is known about an album so far; nil when nothing is.
func (f *Fetcher) yearMiss(m store.Missing) *yearMiss {
	if o := f.yearMisses[m.ID]; o != nil && o.name == m.Name && o.artist == m.Artist {
		return o
	}
	return nil
}

// yearTurn reports whether asking about this album now can bring anything new.
func (f *Fetcher) yearTurn(srcs []yearSource, m store.Missing) bool {
	o := f.yearMiss(m)
	if o == nil {
		o = &yearMiss{}
	}
	if time.Now().Before(o.wait) {
		return false
	}
	left := slices.DeleteFunc(slices.Clone(srcs), func(s yearSource) bool { return o.none[s.yearsFrom()] })
	return len(left) == 0 || slices.ContainsFunc(left, func(s yearSource) bool { return !s.yearsBusy() })
}

// findYear asks the sources that did not answer about this album before. settled: the year is known, or nobody knows it.
func (f *Fetcher) findYear(ctx context.Context, srcs []yearSource, m store.Missing) (year int, settled, failed bool) {
	o := f.yearMiss(m)
	if o == nil {
		o = &yearMiss{name: m.Name, artist: m.Artist, none: map[string]bool{}}
	}
	settled = true
	for _, s := range srcs {
		if o.none[s.yearsFrom()] {
			continue
		}
		y, err := s.Year(egress.To(ctx, s.yearsFrom()), m)
		if y > 0 && err == nil {
			return y, true, false
		}
		if err == nil {
			o.none[s.yearsFrom()] = true
			continue
		}
		settled = false
		var l *later
		if errors.As(err, &l) {
			if l.cause != nil {
				f.Log.Info("a source is busy, release years continue without it", "source", s.yearsFrom(), "until", l.until)
			}
		} else if ctx.Err() == nil {
			failed = true
			o.wait = time.Now().Add(time.Hour)
			f.Log.Warn("release year lookup failed", "album", m.Name, "artist", m.Artist, "err", err)
		}
	}
	if !settled {
		if f.yearMisses == nil {
			f.yearMisses = map[int64]*yearMiss{}
		}
		f.yearMisses[m.ID] = o
	}
	return 0, settled, failed
}
