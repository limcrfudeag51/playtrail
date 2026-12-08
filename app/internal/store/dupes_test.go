package store

import "testing"

func TestFindDuplicates(t *testing.T) {
	st := open(t)
	listen := func(artist, album, track string, ts int64) int64 {
		t.Helper()
		l := Listen{Artists: []string{artist}, Album: album, Track: track, TS: ts}
		if _, _, err := st.AddListen(l); err != nil {
			t.Fatal(err)
		}
		id, _, _, _, _ := st.FindNowPlaying(l)
		return id
	}
	exec := func(q string, a ...any) int64 {
		t.Helper()
		r, err := st.DB.Exec(q, a...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	edit := listen("Obskür", "Bayside", "Bayside - Radio Edit", 100)
	listen("Obskür", "Bayside", "Bayside - Radio Edit", 110)
	paren := listen("Obskür", "Bayside", "Bayside (Radio Edit)", 120)
	listen("Obskür", "Bayside", "Bayside - Club Mix", 130) // another version, not a duplicate
	listen("Michael Jackson", "Bad", "Smooth Criminal", 140)
	listen("Michael Jackson", "Bad", "Smooth Criminal - 2012 Remaster", 150)
	listen("坂本龍一", "千のナイフ", "千のナイフ", 160) // non-Latin names must not fold to "" and clump together
	listen("細野晴臣", "はらいそ", "はらいそ", 170)

	// what an old import left behind: the same artist and album twice
	wil := listen("WILHELM", "Breakaway", "Breakaway", 200)
	listen("WILHELM", "Breakaway", "Breakaway", 210)
	var wilArtist int64
	st.DB.QueryRow(`SELECT artist_id FROM track_artists WHERE track_id=?`, wil).Scan(&wilArtist)
	other := exec(`INSERT INTO artists(name) VALUES('Wilhelm')`)
	alb := exec(`INSERT INTO albums(title) VALUES('breakaway')`)
	exec(`INSERT INTO album_artists(album_id,artist_id,is_primary) VALUES(?,?,1)`, alb, wilArtist)
	comp1 := exec(`INSERT INTO albums(title,various) VALUES('Hits',1)`)
	comp2 := exec(`INSERT INTO albums(title,various) VALUES('Hits',1)`)
	exec(`INSERT INTO album_artists(album_id,artist_id,is_primary) VALUES(?,?,1),(?,?,1)`, comp1, wilArtist, comp2, wilArtist)
	exec(`INSERT INTO artists(name) VALUES('The Shapeshifters'),('Shapeshifters')`)

	d, err := st.FindDuplicates()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Artists) != 2 {
		t.Fatalf("artists %+v, want WILHELM/Wilhelm and (The) Shapeshifters", d.Artists)
	}
	for _, g := range d.Artists {
		if g[0].Name == "WILHELM" && (g[0].ID != wilArtist || g[1].ID != other || g[0].Plays != 2) {
			t.Fatalf("the most played artist comes first: %+v", g)
		}
	}
	if len(d.Albums) != 1 || len(d.Albums[0]) != 2 || d.Albums[0][0].Name != "Breakaway" {
		t.Fatalf("albums %+v, want only Breakaway twice (no compilations)", d.Albums)
	}
	if len(d.Tracks) != 2 {
		t.Fatalf("tracks %+v, want Bayside radio edit and Smooth Criminal", d.Tracks)
	}
	if g := d.Tracks[0]; g[0].ID != edit || g[1].ID != paren || len(g) != 2 {
		t.Fatalf("radio edit group %+v", g)
	}

	// merging a track keeps its listens, and a later scrobble of the old spelling lands on the kept one
	if err := st.MergeTracks(paren, edit); err != nil {
		t.Fatal(err)
	}
	var plays int
	st.DB.QueryRow(`SELECT plays FROM track_stats WHERE track_id=?`, edit).Scan(&plays)
	if plays != 3 {
		t.Fatalf("plays after merge %d, want 3", plays)
	}
	if got := listen("Obskür", "Bayside", "Bayside (Radio Edit)", 300); got != edit {
		t.Fatalf("old spelling went to track %d, want %d", got, edit)
	}
	if err := st.MergeTracks(paren, edit); err == nil {
		t.Fatal("merging a track that is gone should fail")
	}
}
