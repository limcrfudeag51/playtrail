package store

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

// library fills a store with listens over three "years" of 100000 seconds, some with two artists.
func library(t *testing.T) *Store {
	st := open(t)
	r := rand.New(rand.NewPCG(1, 2))
	var ls []Listen
	for i := range 3000 {
		n := r.IntN(400)
		a := []string{fmt.Sprintf("Artist %d", n%90)}
		if n%7 == 0 {
			a = append(a, fmt.Sprintf("Guest %d", n%13))
		}
		ls = append(ls, Listen{Artists: a, Track: fmt.Sprintf("Song %d", n), Album: fmt.Sprintf("Record %d", n%150), TS: 1000 + r.Int64N(100000*int64(1+min(2, n/130))), Client: []string{"", "Tidal"}[i%2]})
	}
	if _, _, err := st.AddListensBatch(ls, 0); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAllPlaysEqualsRangePlays(t *testing.T) {
	st := library(t)
	want, err := st.RangePlays(50000, 150000, false, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.AllPlays(50000, 150000)
	if err != nil || len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("%d listens, want %d the same: %v", len(got), len(want), err)
	}
}

// The first listen of an artist decides, whichever track it was, and also after that listen was deleted.
func TestDiscoveriesFindFirstListens(t *testing.T) {
	st := library(t)
	var track, ts int64
	st.DB.QueryRow(`SELECT track_id,min(ts) FROM listens`).Scan(&track, &ts)
	if err := st.DeleteListen(track, ts); err != nil {
		t.Fatal(err)
	}
	for _, w := range [][2]int64{{0, 100000}, {100000, 200000}, {101000, 101500}, {200000, 400000}, {900000, 900001}} {
		rows, err := st.DB.Query(`SELECT a.id,a.name,NULL,a.image,NULL,sum(CASE WHEN l.ts<? THEN 1 ELSE 0 END) c,max(l.ts)
			FROM listens l JOIN track_artists ta ON ta.track_id=l.track_id JOIN artists a ON a.id=ta.artist_id
			GROUP BY a.id HAVING min(l.ts)>=? AND min(l.ts)<? ORDER BY c DESC,a.name`, w[1], w[0], w[1])
		want, err := scanItems(rows, err, "artist")
		if err != nil {
			t.Fatal(err)
		}
		got, n, err := st.Discoveries(w[0], w[1], 5)
		if err != nil || n != len(want) || !reflect.DeepEqual(got, want[:min(5, len(want))]) {
			t.Errorf("%v: %d found, want %d\n%v\n%v (%v)", w, n, len(want), got, want, err)
		}
	}
}
