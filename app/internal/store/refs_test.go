package store

import "testing"

func TestSplitRefs(t *testing.T) {
	sub, refs := splitRefs("7\x1fTyler, The Creator\x1e9\x1fFrank Ocean")
	if sub != "Tyler, The Creator, Frank Ocean" || len(refs) != 2 || refs[0] != (Ref{7, "Tyler, The Creator"}) || refs[1].ID != 9 {
		t.Fatalf("got %q %+v", sub, refs)
	}
	if sub, refs := splitRefs("Plain Artist"); sub != "Plain Artist" || refs != nil {
		t.Fatalf("plain text changed: %q %+v", sub, refs)
	}
}
