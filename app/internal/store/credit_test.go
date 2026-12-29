package store

import (
	"path/filepath"
	"strings"
	"testing"
)

func creditStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// play stores a listen and returns the artists of its track, in the order they were made.
func play(t *testing.T, st *Store, ts int64, l Listen) string {
	t.Helper()
	l.TS = ts * 10000
	if l.Track == "" {
		l.Track = "Tune"
	}
	if l.Album == "" {
		l.Album = "Record"
	}
	_, id, err := st.AddListen(l)
	if err != nil {
		t.Fatal(err)
	}
	names, err := column[string](st.DB.Query(`SELECT a.name FROM track_artists x JOIN artists a ON a.id=x.artist_id WHERE x.track_id=? ORDER BY a.id`, id))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(names, " | ")
}

func by(names ...string) Listen { return Listen{Artists: names} }

func TestCreditSplitByIDs(t *testing.T) {
	for _, c := range []struct {
		name string
		ids  []string
		want string
	}{
		{"North, South", []string{"n", "s"}, "North | South"},
		{"North & South", []string{"n", "s"}, "North | South"},
		{"Tyler, The Creator", []string{"t"}, "Tyler, The Creator"},
		{"Earth, Wind & Fire", []string{"e"}, "Earth, Wind & Fire"},
		{"Simon & Garfunkel", []string{"s"}, "Simon & Garfunkel"},
		{"Tyler, The Creator & North", []string{"t", "n"}, "Tyler, The Creator & North"}, // three parts, two ids: do not guess
		{"Tyler, The Creator x North", []string{"t", "n"}, "Tyler, The Creator x North"},
		{"North, South", []string{"n", "n"}, "North, South"},
		{"North, South", []string{"n", ""}, "North, South"},
		{"North, South", nil, "North, South"},
	} {
		st := creditStore(t)
		if got := play(t, st, 1, Listen{Artists: []string{c.name}, ArtistMBIDs: c.ids}); got != c.want {
			t.Errorf("%q with ids %q: got %q, want %q", c.name, c.ids, got, c.want)
		}
	}
}

func TestCreditSplitByLibrary(t *testing.T) {
	st := creditStore(t)
	for i, n := range []string{"North", "South", "Simon", "Garfunkel", "Tyler", "The Creator", "Earth"} {
		play(t, st, int64(i+1), Listen{Artists: []string{n}, Album: n})
	}
	for i, c := range [][2]string{
		{"North, South", "North | South"},
		{"North, Unknown", "North, Unknown"},
		{"Simon & Garfunkel", "Simon & Garfunkel"},
		{"Tyler, The Creator", "Tyler, The Creator"},
		{"Earth, Wind & Fire", "Earth, Wind & Fire"},
	} {
		if got := play(t, st, int64(i+20), Listen{Artists: []string{c[0]}, Album: "Joint " + c[0]}); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
	// a source that names each artist apart is right about a comma, and so is a single id
	st = creditStore(t)
	play(t, st, 1, by("North"))
	play(t, st, 2, by("South"))
	if got := play(t, st, 3, Listen{Artists: []string{"North, South"}, Exact: true, Album: "X"}); got != "North, South" {
		t.Errorf("exact name: got %q", got)
	}
	st = creditStore(t)
	play(t, st, 1, by("North"))
	play(t, st, 2, by("South"))
	if got := play(t, st, 3, Listen{Artists: []string{"North, South"}, ArtistMBIDs: []string{"ns"}, Album: "X"}); got != "North, South" {
		t.Errorf("one id: got %q", got)
	}
}

// The credit was stored as one artist before; the two are known as a pair. New listens go to the two,
// without a second copy of the album, and what was stored stays.
func TestCreditStoredEarlierAsOne(t *testing.T) {
	st := creditStore(t)
	play(t, st, 1, Listen{Artists: []string{"North, South"}, ArtistMBIDs: []string{"n"}, Track: "Old", Album: "Joint"})
	play(t, st, 2, Listen{Artists: []string{"North", "South"}, Track: "Other", Album: "Other"})
	if got := play(t, st, 3, Listen{Artists: []string{"North, South"}, Track: "New", Album: "Joint"}); got != "North | South" {
		t.Errorf("new track: got %q", got)
	}
	if got := play(t, st, 4, Listen{Artists: []string{"North, South"}, ArtistMBIDs: []string{"n", "s"}, Track: "Newer", Album: "Joint"}); got != "North | South" {
		t.Errorf("with ids: got %q", got)
	}
	if got := play(t, st, 5, Listen{Artists: []string{"North"}, ArtistMBIDs: []string{"n"}, Track: "Solo", Album: "Solo"}); got != "North" {
		t.Errorf("North alone: got %q", got)
	}
	var albums, whole int
	st.DB.QueryRow(`SELECT count(*) FROM albums WHERE title='Joint'`).Scan(&albums)
	st.DB.QueryRow(`SELECT count(*) FROM artists WHERE name='North, South'`).Scan(&whole)
	if albums != 1 || whole != 1 {
		t.Errorf("%d albums called Joint and %d stored credits, want 1 and 1", albums, whole)
	}
}

func TestCreditKeepsWhatTheUserChose(t *testing.T) {
	ids := []string{"n", "s"}
	st := creditStore(t)
	play(t, st, 1, by("North, South"))
	play(t, st, 2, by("Duo"))
	from, _ := findAlias(st.DB, "artist", "North, South")
	into, _ := findAlias(st.DB, "artist", "Duo")
	if err := st.MergeArtists(from, into); err != nil {
		t.Fatal(err)
	}
	play(t, st, 3, Listen{Artists: []string{"North", "South"}, Album: "Pair"})
	for i, m := range [][]string{nil, ids} {
		if got := play(t, st, int64(4+i), Listen{Artists: []string{"North, South"}, ArtistMBIDs: m, Album: "New"}); got != "Duo" {
			t.Errorf("merged by the user, ids %q: got %q", m, got)
		}
	}

	st = creditStore(t)
	play(t, st, 1, by("One, Two & Three"))
	id, _ := findAlias(st.DB, "artist", "One, Two & Three")
	if _, err := st.SplitArtist(id, []string{"One", "Two & Three"}); err != nil {
		t.Fatal(err)
	}
	if got := play(t, st, 2, Listen{Artists: []string{"One, Two & Three"}, ArtistMBIDs: []string{"1", "2", "3"}, Album: "New"}); got != "One | Two & Three" {
		t.Errorf("split by the user: got %q", got)
	}
}

// Band names with a comma stay whole, also when the library knows the parts (from a wrong split, or another act).
func TestBandNamesStayWhole(t *testing.T) {
	st := creditStore(t)
	add := func(ts int64, artists ...string) {
		t.Helper()
		if _, _, err := st.AddListen(Listen{Artists: artists, Exact: true, Track: artists[0], Album: artists[0], TS: ts}); err != nil {
			t.Fatal(err)
		}
	}
	bands := map[string][]string{"Earth, Wind & Fire": {"Earth", "Wind & Fire"}, "Crosby, Stills & Nash": {"Crosby", "Stills & Nash"}, "Tyler, The Creator": {"Tyler", "The Creator"}}
	ts := int64(1000)
	for _, parts := range bands {
		add(ts, parts...)
		add(ts+1000, parts[0])
		add(ts+2000, parts[1])
		ts += 3000
	}
	for name := range bands {
		if got := play(t, st, ts, Listen{Artists: []string{name}, Album: "New " + name}); got != name {
			t.Errorf("%s was credited to %s", name, got)
		}
		ts += 1000
	}
}

// Each case is a library of its own: tracks with their artists. want is what is suggested, "+" for sure and "?" for a guess.
func TestStoredCreditRules(t *testing.T) {
	run := func(st *Store, name string) string {
		t.Helper()
		found, err := st.StoredCredits()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range found {
			if c.Name == name {
				return map[bool]string{true: "+ ", false: "? "}[c.Sure] + strings.Join(c.Names, " | ")
			}
		}
		return ""
	}
	fill := func(tracks [][]string) *Store {
		t.Helper()
		st := creditStore(t)
		for i, artists := range tracks {
			title := strings.Join(artists, "/")
			play(t, st, int64(i+1), Listen{Artists: artists, Exact: true, Track: title, Album: title})
		}
		return st
	}
	pair := []string{"North", "South"}
	for what, c := range map[string]struct {
		name   string
		others [][]string
		want   string
	}{
		"&":                       {"North & South", [][]string{pair}, "+ North | South"},
		"and":                     {"North and South", [][]string{pair}, "+ North | South"},
		"+":                       {"North + South", [][]string{pair}, "+ North | South"},
		"x":                       {"North x South", [][]string{pair}, "+ North | South"},
		"feat.":                   {"North feat. South", [][]string{pair}, "+ North | South"},
		"comma and &":             {"North, South & West", [][]string{{"North", "South", "West"}}, "+ North | South | West"},
		"known apart":             {"North & South", [][]string{{"North"}, {"South"}}, "? North | South"},
		"comma, one unknown":      {"North, Nobody", [][]string{{"North"}}, "? North | Nobody"},
		"comma, all unknown":      {"Nobody, Noone", nil, "? Nobody | Noone"},
		"&, one unknown":          {"North & The Bad Winds", [][]string{{"North"}}, ""},
		"&, all unknown":          {"Nobody & Noone", nil, ""},
		"unknown duo after comma": {"North, Nobody & Noone", [][]string{{"North"}}, "? North | Nobody & Noone"},
		"longest known name":      {"North & South & West", [][]string{{"North & South", "West"}, {"North"}, {"South"}}, "+ North & South | West"},
		"credit inside a credit":  {"North & South & West", [][]string{{"North & South"}, {"North", "South", "West"}}, "+ North | South | West"},
		"an act beside another":   {"North & South", [][]string{pair, {"North & South", "West"}}, ""},
		"The, unknown":            {"Tyler, The Creator", nil, ""},
		"The, known together":     {"Tyler, The Creator", [][]string{{"Tyler", "The Creator"}}, "? Tyler | The Creator"},
		"band, unknown":           {"Earth, Wind & Fire", nil, ""},
		"band, known together":    {"Earth, Wind & Fire", [][]string{{"Earth", "Wind & Fire"}}, "? Earth | Wind & Fire"},
		"comma in brackets":       {"North (East, West)", [][]string{{"North"}}, ""},
		"slash":                   {"North / South", [][]string{pair}, ""},
	} {
		if got := run(fill(append([][]string{{c.name}}, c.others...)), c.name); got != c.want {
			t.Errorf("%s: %q gave %q, want %q", what, c.name, got, c.want)
		}
	}

	// what someone decided stays
	id := func(st *Store, name string) int64 {
		id, _ := findAlias(st.DB, "artist", name)
		return id
	}
	for what, c := range map[string]struct {
		change func(*Store) error
		want   string
	}{
		"nothing":                   {func(st *Store) error { return nil }, "+ North | South"},
		"kept":                      {func(st *Store) error { return st.KeepWhole(id(st, "North & South"), false) }, ""},
		"merged":                    {func(st *Store) error { return st.MergeArtists(id(st, "Duo"), id(st, "North & South")) }, ""},
		"renamed":                   {func(st *Store) error { return st.Rename("artist", id(st, "North & South"), "South & North") }, ""},
		"renamed to another joiner": {func(st *Store) error { return st.Rename("artist", id(st, "North & South"), "North and South") }, ""},
		"merged with a spelling": {func(st *Store) error {
			play(t, st, 9, Listen{Artists: []string{"North + South"}, Exact: true, Album: "Spelling"})
			return st.MergeArtists(id(st, "North + South"), id(st, "North & South"))
		}, ""},
		"old merge": {func(st *Store) error {
			return addAlias(st.DB, "artist", id(st, "North & South"), "Duo of North", "scrobble", false)
		}, ""},
		"spelling": {func(st *Store) error {
			return addAlias(st.DB, "artist", id(st, "North & South"), "North, South", "Canonical", false)
		}, "+ North | South"},
		"an id of its own": {func(st *Store) error {
			_, err := st.DB.Exec(`UPDATE artists SET mbid='duo' WHERE id=?`, id(st, "North & South"))
			return err
		}, "? North | South"},
		"picture": {func(st *Store) error {
			_, err := st.DB.Exec(`INSERT INTO settings VALUES(?,'chosen')`, ownPictureKey("artist", id(st, "North & South")))
			return err
		}, ""},
	} {
		st := fill([][]string{{"North & South"}, pair, {"Duo"}})
		if err := c.change(st); err != nil {
			t.Fatal(what, err)
		}
		var now string
		st.DB.QueryRow(`SELECT name FROM artists WHERE id=?`, id(st, "North & South")).Scan(&now)
		if got := run(st, now); got != c.want {
			t.Errorf("%s: got %q, want %q", what, got, c.want)
		}
	}
}

// Suggesting is wider than splitting by itself: a new listen with "A & B" stays whole, also when A and B are a pair.
func TestSuggestedCreditStaysWholeForNewListens(t *testing.T) {
	st := creditStore(t)
	play(t, st, 1, Listen{Artists: []string{"North", "South"}, Album: "Pair"})
	for i, name := range []string{"North & South", "North feat. South", "North, Nobody"} {
		if got := play(t, st, int64(2+i), Listen{Artists: []string{name}, Album: name}); got != name {
			t.Errorf("%q went to %q", name, got)
		}
	}
	if found, err := st.StoredCredits(); err != nil || len(found) != 3 || !found[0].Sure || !found[1].Sure || found[2].Sure {
		t.Errorf("suggested: %+v %v", found, err)
	}
}
