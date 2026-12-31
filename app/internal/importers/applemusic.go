package importers

import (
	"bufio"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/store"
)

// ---------- Apple Music: "Apple Music - Play History Daily Tracks.csv" from privacy.apple.com ----------
//
// One row per track and day, with the hours it was played in and a play count, but no exact times and no album.
// The other file, "Apple Music Play Activity.csv", has exact times but no dependable artist, so it is refused.

type appleMusic struct{}

func init() { register(appleMusic{}) }

func (appleMusic) ID() string   { return "applemusic" }
func (appleMusic) Name() string { return "Apple Music" }
func (appleMusic) Hint() string {
	return "Request a copy of your data at privacy.apple.com, unpack it and choose \"Apple Music - Play History Daily Tracks.csv\". Apple only gives the hour, so times are approximate."
}

// PerDay tells Run to compare the number of plays per track and day, because the times are approximate.
func (appleMusic) PerDay() bool { return true }

const (
	appleMinPlay = 30_000     // ms, the same threshold as for Spotify
	appleDayMS   = 86_400_000 // more than a day of one track in one day is a broken row
)

type applePlay struct {
	artist, track string
	secs          int
}

func (appleMusic) Parse(r io.Reader, emit func(store.Listen) error, leave func(why string)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	if b, _ := br.Peek(2); string(b) == "PK" {
		return errChoose("This is a ZIP. Unpack it and choose \"Apple Music - Play History Daily Tracks.csv\"")
	}
	cr, idx, err := csvWithHead(br)
	if err != nil {
		return err
	}
	for _, need := range []string{"track description", "date played", "play count", "play duration milliseconds"} {
		if _, ok := idx[need]; !ok {
			if _, activity := idx["event start timestamp"]; activity {
				return errChoose("This file has no dependable artist names. Choose \"Apple Music - Play History Daily Tracks.csv\"")
			}
			_, last := idx["last played date"]
			if _, ref := idx["track reference"]; ref || last {
				return errChoose("This is another list from Apple. Choose \"Apple Music - Play History Daily Tracks.csv\"")
			}
			return errFormat("column '" + need + "' is missing")
		}
	}
	get := func(row []string, k string) string {
		if i, ok := idx[k]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	byHour := map[int64][]applePlay{} // start of the hour -> what was played in it, in the order of the file
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errFormat(err.Error())
		}
		if m := get(row, "media type"); m != "" && !strings.EqualFold(m, "AUDIO") {
			leave(NoMusic)
			continue
		}
		count, _ := strconv.ParseInt(get(row, "play count"), 10, 64)
		ms, _ := strconv.ParseInt(get(row, "play duration milliseconds"), 10, 64)
		if ms > appleDayMS {
			leave(Incomplete)
			continue
		}
		if count < 1 || ms/count < appleMinPlay { // Apple counts no play for what was skipped
			leave(TooShort)
			continue
		}
		// "Artist - Title"; a title can hold " - " too, so the first one counts
		artist, track, _ := strings.Cut(get(row, "track description"), " - ")
		artist, track = strings.TrimSpace(artist), strings.TrimSpace(track)
		day, err := time.Parse("20060102", strings.ReplaceAll(get(row, "date played"), "-", ""))
		if err != nil || artist == "" || track == "" {
			leave(Incomplete)
			continue
		}
		hours := appleHours(get(row, "hours"))
		p := applePlay{artist, track, int(ms / count / 1000)}
		for i := 0; i < int(count); i++ {
			h := day.Unix() + 3600*hours[i*len(hours)/int(count)]
			byHour[h] = append(byHour[h], p)
		}
	}
	starts := make([]int64, 0, len(byHour))
	for h := range byHour {
		starts = append(starts, h)
	}
	sort.Slice(starts, func(a, b int) bool { return starts[a] < starts[b] })
	for _, h := range starts {
		plays, total, at := byHour[h], 0, 0
		for _, p := range plays {
			total += p.secs
		}
		for _, p := range plays { // one after another, squeezed if they do not fit in the hour
			ts := h + int64(at)
			if total > 3600 {
				ts = h + int64(at)*3600/int64(total)
			}
			at += p.secs
			if err := emit(store.Listen{Artists: []string{p.artist}, Track: p.track, TS: ts, Client: "Apple Music", Duration: p.secs}); err != nil {
				return err
			}
		}
	}
	return nil
}

// appleHours reads "15" or "15, 21"; without a usable hour it is noon.
func appleHours(s string) []int64 {
	var out []int64
	for _, p := range strings.Split(s, ",") {
		if h, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && h >= 0 && h < 24 {
			out = append(out, h)
		}
	}
	if len(out) == 0 {
		return []int64{12}
	}
	return out
}
