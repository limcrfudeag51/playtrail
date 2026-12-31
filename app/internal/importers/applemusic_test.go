package importers

import (
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

const appleHead = "Country,Track Identifier,Media type,Date Played,Hours,Play Duration Milliseconds,Source Type,Play Count,Skip Count,Ignore For Recommendations,Track Reference,Track Description\n"

func appleRow(media, day, hours, ms, count, desc string) string {
	return `"NL","1","` + media + `","` + day + `","` + hours + `","` + ms + `","IPHONE","` + count + `","0","","1","` + desc + "\"\n"
}

func TestAppleMusicTimesAndFilters(t *testing.T) {
	var got []store.Listen
	data := "\xEF\xBB\xBF" + appleHead +
		appleRow("AUDIO", "20231114", "15, 21", "600000", "3", "Band - Tune - Live") +
		appleRow("AUDIO", "20231114", "15", "180000", "1", "Other - Song") +
		appleRow("AUDIO", "20231114", "15", "9000", "1", "Band - Skipped") +
		appleRow("AUDIO", "20231114", "15", "200000", "0", "Band - Not counted") +
		appleRow("VIDEO", "20231114", "15", "200000", "1", "Band - Clip") +
		appleRow("AUDIO", "20231113", "", "200000", "1", "Band - Earlier")
	if err := (appleMusic{}).Parse(strings.NewReader(data), func(l store.Listen) error { got = append(got, l); return nil }, func(string) {}); err != nil {
		t.Fatal(err)
	}
	want := []string{"13 12:00:00 Band|Earlier", "14 15:00:00 Band|Tune - Live", "14 15:03:20 Band|Tune - Live", "14 15:06:40 Other|Song", "14 21:00:00 Band|Tune - Live"}
	var out []string
	for _, l := range got {
		out = append(out, time.Unix(l.TS, 0).UTC().Format("02 15:04:05 ")+l.Artists[0]+"|"+l.Track)
	}
	if strings.Join(out, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(out, "\n"), strings.Join(want, "\n"))
	}
	if got[1].Duration != 200 || got[1].Client != "Apple Music" {
		t.Errorf("%+v", got[1])
	}
}

func TestAppleMusicBusyHourStaysInTheHour(t *testing.T) {
	st := newStore(t)
	// 40 plays of 200 s do not fit in an hour, and must all be kept within it
	if s := run(t, st, "applemusic", appleHead+appleRow("AUDIO", "20231114", "15", "8000000", "40", "Band - Loop")); s.Added != 40 {
		t.Fatalf("%+v", s)
	}
	h := time.Date(2023, 11, 14, 15, 0, 0, 0, time.UTC).Unix()
	var n int
	if err := st.DB.QueryRow(`SELECT count(*) FROM listens WHERE ts>=? AND ts<?`, h, h+3600).Scan(&n); err != nil || n != 40 {
		t.Fatalf("in the hour: %d, %v", n, err)
	}
}

func TestAppleMusicOnlyAddsWhatIsMissing(t *testing.T) {
	st := newStore(t)
	// already sent live by another app, at another minute of that day
	if _, _, err := st.AddListen(store.Listen{Artists: []string{"Bänd"}, Track: "tune", Album: "Record", TS: time.Date(2023, 11, 14, 15, 40, 0, 0, time.UTC).Unix()}); err != nil {
		t.Fatal(err)
	}
	first := appleHead + appleRow("AUDIO", "20231114", "15", "400000", "2", "Band - Tune") + appleRow("AUDIO", "20231114", "16", "200000", "1", "Band - Tune")
	if s := run(t, st, "applemusic", first); s.Added != 2 || s.Skipped != 1 {
		t.Fatalf("three plays, one was there: %+v", s)
	}
	if s := run(t, st, "applemusic", first); s.Added != 0 || s.Skipped != 3 {
		t.Fatalf("again: %+v", s)
	}
	later := appleHead + appleRow("AUDIO", "20231115", "9", "200000", "1", "Band - New") + first[len(appleHead):] + appleRow("AUDIO", "20231114", "20", "200000", "1", "Band - Tune")
	if s := run(t, st, "applemusic", later); s.Added != 2 || s.Skipped != 3 {
		t.Fatalf("a newer download adds only the new plays: %+v", s)
	}
	// under another name they are still the same plays
	var id int64
	if err := st.DB.QueryRow(`SELECT id FROM tracks WHERE title='New'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := st.Rename("track", id, "Newer"); err != nil {
		t.Fatal(err)
	}
	if s := run(t, st, "applemusic", later); s.Added != 0 || s.Skipped != 5 {
		t.Fatalf("after another name: %+v", s)
	}
}

func TestAppleMusicBadRowsAndFiles(t *testing.T) {
	st := newStore(t)
	bad := appleHead + appleRow("AUDIO", "20231114", "15", "200000", "1", "No artist here") + appleRow("AUDIO", "yesterday", "15", "200000", "1", "Band - Tune")
	if s := run(t, st, "applemusic", bad); s.Added != 0 || s.Left[Incomplete] != 2 {
		t.Fatalf("%+v", s)
	}
	for name, c := range map[string][2]string{
		"zip":      {"PK\x03\x04rest", "Unpack"},
		"activity": {"Song Name,Album Name,Event Start Timestamp\n", "Daily Tracks"},
		"last":     {"\"Track Name\",\"Last Played Date\",\"Is User Initiated\"\n", "another list from Apple"},
		"recent":   {"\"Last Modified\",\"Track Description\",\"Track Reference\",\"Total plays\"\n", "another list from Apple"},
		"other":    {"a,b\n1,2\n", "track description"},
	} {
		if _, err := Run(st, appleMusic{}, strings.NewReader(c[0]), nil); err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
