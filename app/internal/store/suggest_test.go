package store

import (
	"slices"
	"testing"
)

func TestMergeSuggestions(t *testing.T) {
	st := open(t)
	ts := int64(1000)
	play := func(artist, album string, tracks ...string) {
		t.Helper()
		for _, tr := range tracks {
			ts += 300
			if _, _, err := st.AddListen(Listen{Artists: []string{artist}, Album: album, Track: tr, TS: ts}); err != nil {
				t.Fatal(err)
			}
		}
	}
	play("Band", "Red", "One", "Two", "Three", "Four")
	play("Band", "Red (Deluxe Edition)", "One", "Five")
	play("Band", "Red - 2011 Remaster", "Two")
	play("Band", "Red (Live)", "Other")
	play("Band", "Two", "Two")                 // the single of a track on it
	play("Band", "Hits", "One", "A", "B", "C") // one track in common is not enough
	play("Someone Else", "Red", "Nothing")
	play("Band", "Night Songs Vol. 1", "x1")
	play("Band", "Night Songs Vol. 2", "x2")
	play("Band", "Nigth Songs Vol. 1", "x3")
	play("Bob Marley", "Exodus", "Jamming")
	play("Bob Marley & The Wailers", "Kaya", "Is This Love")
	play("Bob Marley & Friend", "Duo", "Song")
	play("Metallica", "Load", "Until It Sleeps")
	play("Metalica", "Reload", "Fuel")
	play("Кино", "Группа крови", "Звезда", "Война")
	play("Kino", "Группа крови", "Звезда", "Война")
	play("Queen", "Jazz", "Mustapha")
	play("Queen Latifah", "Order", "Come")

	check := func(kind, name string, want ...string) {
		t.Helper()
		var id int64
		k := mergeTables[kind]
		if err := st.DB.QueryRow(`SELECT id FROM `+k.table+` WHERE `+k.name+`=? ORDER BY id`, name).Scan(&id); err != nil {
			t.Fatal(name, err)
		}
		found, err := st.MergeSuggestions(kind, id)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, m := range found {
			got = append(got, m.Why+": "+m.Name)
		}
		if !slices.Equal(got, want) && len(got)+len(want) > 0 {
			t.Errorf("%s %q: got %q, want %q", kind, name, got, want)
		}
	}
	check("album", "Red", "name: Red (Deluxe Edition)", "name: Red - 2011 Remaster", "tracks: Two")
	check("album", "Red (Live)")
	check("album", "Night Songs Vol. 1", "similar: Nigth Songs Vol. 1")
	check("album", "Night Songs Vol. 2")
	check("artist", "Bob Marley", "similar: Bob Marley & The Wailers")
	check("artist", "Metallica", "similar: Metalica")
	check("artist", "Кино", "tracks: Kino")
	check("artist", "Queen")

	var a, b int64
	st.DB.QueryRow(`SELECT id FROM artists WHERE name='Metallica'`).Scan(&a)
	st.DB.QueryRow(`SELECT id FROM artists WHERE name='Metalica'`).Scan(&b)
	if err := st.NotDupes("artist", []int64{a, b}, false); err != nil {
		t.Fatal(err)
	}
	check("artist", "Metallica") // told apart: not suggested here either
	if _, err := st.MergeSuggestions("album", 99999); err == nil {
		t.Error("an unknown album must be refused")
	}
}
