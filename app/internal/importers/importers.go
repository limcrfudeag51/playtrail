// Package importers turns export files from other services into store.Listen values.
// To add a source: create a file in this package with a type that implements Importer and
// call register() from an init() function. Nothing else needs to change.
package importers

import (
	"fmt"
	"io"
	"sort"
	"time"

	"playtrail/internal/store"
)

// Importer parses one export format. Parse must call emit once per listen and stop at the first error.
type Importer interface {
	ID() string   // short key used in the API/UI, e.g. "spotify"
	Name() string // label for the UI
	Hint() string // one line: which file to upload
	Parse(r io.Reader, emit func(store.Listen) error) error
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
}

// Run feeds an export file into the store in transaction batches, skipping duplicates within 2 minutes
// (or per day, see perDay; such an importer must emit its listens in order of time).
func Run(st *store.Store, imp Importer, r io.Reader) (Summary, error) {
	const batchSize = 500
	var (
		sum   Summary
		buf   = make([]store.Listen, 0, batchSize)
		maxTS = time.Now().Unix() + 86400

		window int64          = 120
		day    int64          = -1
		known  map[string]int // plays already there on that day
	)
	if d, ok := imp.(perDay); ok && d.PerDay() {
		window = 0
	}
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
	err := imp.Parse(r, func(l store.Listen) error {
		sum.Read++
		if l.Track == "" || len(l.Artists) == 0 || l.TS <= 0 || l.TS > maxTS {
			sum.Invalid++
			return nil
		}
		if window == 0 {
			if d := l.TS / 86400; d != day {
				var err error
				if known, err = st.PlaysBetween(d*86400, (d+1)*86400); err != nil {
					return fmt.Errorf("reading the day: %w", err)
				}
				day = d
			}
			if k := store.PlayKey(l.Artists[0], l.Track); known[k] > 0 {
				known[k]--
				sum.Skipped++
				return nil
			}
		}
		buf = append(buf, l)
		if len(buf) >= batchSize {
			return flush()
		}
		return nil
	})
	if err != nil {
		return sum, err
	}
	if err := flush(); err != nil {
		return sum, err
	}
	return sum, nil
}
