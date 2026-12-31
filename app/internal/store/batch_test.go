package store

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
)

// A batch may skip the search for doubles outside what is stored, and must then keep exactly what the search would have kept.
func TestBatchKeepsWhatOneByOneKeeps(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	var up []Listen
	for ts := int64(10000); len(up) < 600; ts += []int64{0, 1, 60, 119, 120, 121, 300}[r.IntN(7)] {
		up = append(up, Listen{Artists: []string{"Band"}, Track: fmt.Sprintf("Song %d", r.IntN(3)), Album: "Record", TS: ts})
	}
	down, mixed := make([]Listen, len(up)), make([]Listen, len(up))
	for i, j := range r.Perm(len(up)) {
		down[len(up)-1-i], mixed[i] = up[i], up[j]
	}
	for name, ls := range map[string][]Listen{"oldest first": up, "newest first": down, "mixed": mixed} {
		one, many := open(t), open(t)
		for _, l := range ls {
			if _, err := one.AddListenNear(l, 120); err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; i < len(ls); i += 50 {
			if _, _, err := many.AddListensBatch(ls[i:i+50], 120); err != nil {
				t.Fatal(err)
			}
		}
		a, _ := one.RangePlays(0, 1<<40, false, 10000)
		b, _ := many.RangePlays(0, 1<<40, false, 10000)
		if len(a) == len(ls) || !reflect.DeepEqual(a, b) {
			t.Errorf("%s: one by one keeps %d of %d, in batches %d", name, len(a), len(ls), len(b))
		}
	}
}
