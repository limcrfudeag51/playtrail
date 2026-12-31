// Package importers turns export files from other services into store.Listen values.
// To add a source: create a file in this package with a type that implements Importer and
// call register() from an init() function. Nothing else needs to change.
package importers

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"time"

	"playtrail/internal/store"
)

// Why a line of an export is no listen. An import tells how many there were of each.
const (
	TooShort   = "short"      // under 30 seconds
	NoMusic    = "media"      // videos and podcasts
	Incomplete = "incomplete" // no usable artist, title or date
)

// Importer parses one export format. Parse must call emit once per listen and stop at the first error,
// and call leave for every line it leaves out itself.
type Importer interface {
	ID() string   // short key used in the API/UI, e.g. "spotify"
	Name() string // label for the UI
	Hint() string // one line: which file to upload
	Parse(r io.Reader, emit func(store.Listen) error, leave func(why string)) error
}

// perDay is for an export without exact times: Run then compares how often a track was played on a day (UTC)
// with what is already there, and only adds the plays that are missing.
type perDay interface{ PerDay() bool }

var registry = map[string]Importer{}

func register(i Importer) { registry[i.ID()] = i }

// All lists importers sorted by ID.
func All() []Importer {
	out := make([]Importer, 0, len(registry))
	for _, i := range registry {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID() < out[b].ID() })
	return out
}

func Get(id string) (Importer, bool) { i, ok := registry[id]; return i, ok }

// Summary reports what an import did.
type Summary struct {
	Read, Added, Skipped, Invalid int
	Left                          map[string]int // lines the importer left out, by reason
}

// Run feeds an export file into the store in transaction batches, skipping duplicates within 2 minutes,
// or only on the same second in an export of Playtrail itself (store.Listen.Own)
// (or per day, see perDay; such an importer must emit its listens in order of time, never two of a track at one moment).
// see, when set, gets every listen in the file that can be stored, also those that are already there.
func Run(st *store.Store, imp Importer, r io.Reader, see func(store.Listen)) (Summary, error) {
	const batchSize = 2000
	var (
		sum   = Summary{Left: map[string]int{}}
		buf   = make([]store.Listen, 0, batchSize)
		maxTS = time.Now().Unix() + 86400

		window int64          = 120
		day    int64          = -1
		today  []store.Listen // what the file has on that day
	)
	if d, ok := imp.(perDay); ok && d.PerDay() {
		window = 0
	}
	src := &source{r: r}
	flush := func() error {
		if len(buf) == 0 {
			return nil
		}
		added, invalid, err := st.AddListensBatch(buf, window)
		if err != nil {
			return fmt.Errorf("saving batch: %w", err)
		}
		sum.Added += added
		sum.Invalid += invalid
		sum.Skipped += len(buf) - added - invalid
		buf = buf[:0]
		return nil
	}
	add := func(l store.Listen) error {
		buf = append(buf, l)
		if len(buf) >= batchSize {
			return flush()
		}
		return nil
	}
	endDay := func() error {
		if len(today) == 0 {
			return nil
		}
		missing, err := notThereYet(st, day, today)
		if err != nil {
			return err
		}
		sum.Skipped += len(today) - len(missing)
		today = today[:0]
		for _, l := range missing {
			if err := add(l); err != nil {
				return err
			}
		}
		return nil
	}
	err := imp.Parse(src, func(l store.Listen) error {
		sum.Read++
		if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 || l.TS > maxTS {
			sum.Invalid++
			return nil
		}
		if see != nil {
			see(l)
		}
		if window > 0 {
			return add(l)
		}
		if d := l.TS / 86400; d != day {
			if err := endDay(); err != nil {
				return err
			}
			day = d
		}
		today = append(today, l)
		return nil
	}, func(why string) { sum.Left[why]++ })
	if src.err != nil { // the file did not come in whole: whatever the importer made of the part that did
		return sum, fmt.Errorf("reading the file: %w", src.err)
	}
	if err != nil {
		return sum, err
	}
	if err := errors.Join(endDay(), flush()); err != nil {
		return sum, err
	}
	return sum, nil
}

// source remembers why a file could not be read to its end.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && err != io.EOF {
		s.err = err
	}
	return n, err
}

// notThereYet leaves out the plays of one day that are already there. The times in such a file are a guess, so each play
// that is there takes away the one of that track closest to it: what is left never lands on top of it.
func notThereYet(st *store.Store, day int64, plays []store.Listen) ([]store.Listen, error) {
	known, err := st.PlaysBetween(day*86400, (day+1)*86400)
	if err != nil {
		return nil, fmt.Errorf("reading the day: %w", err)
	}
	byKey := map[string][]int{} // the plays of each track, as places in plays
	for i, l := range plays {
		k := store.PlayKey(l.Artists[0], l.Track)
		if len(known[k]) == 0 && len(known) > 0 { // it can have another name by now
			names, err := st.PlayKeysNow(l.Artists[0], l.Track)
			if err != nil {
				return nil, fmt.Errorf("looking up names: %w", err)
			}
			for _, n := range names {
				if len(known[n]) > 0 {
					k = n
					break
				}
			}
		}
		byKey[k] = append(byKey[k], i)
	}
	there := make([]bool, len(plays))
	for k, at := range byKey {
		away := func(ts int64, i int) int64 { return max(ts-plays[i].TS, plays[i].TS-ts) }
		for _, ts := range known[k] {
			if len(at) == 0 {
				break
			}
			best := 0
			for i := range at {
				if away(ts, at[i]) < away(ts, at[best]) {
					best = i
				}
			}
			there[at[best]] = true
			at = slices.Delete(at, best, best+1)
		}
	}
	var out []store.Listen
	for i, l := range plays {
		if !there[i] {
			out = append(out, l)
		}
	}
	return out, nil
}
