package server

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestLbArtists(t *testing.T) {
	two := lbInfo{SpotifyArtistIDs: []string{"a", "b"}}
	one := lbInfo{SpotifyArtistIDs: []string{"a"}}
	for _, c := range []struct {
		name string
		in   lbInfo
		want []string
	}{
		{"Tove Lo, Grand Theft Auto VI", two, []string{"Tove Lo", "Grand Theft Auto VI"}},
		{"Tyler, The Creator", one, []string{"Tyler, The Creator"}},
		{"Tyler, The Creator", two, []string{"Tyler", "The Creator"}},
		{"A, B, C", two, []string{"A, B, C"}}, // count mismatch: do not guess
		{"X", lbInfo{ArtistNames: []string{"X1", "X2"}}, []string{"X1", "X2"}},
	} {
		if got := lbArtists(c.name, c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestListenedAtMayBeFloat(t *testing.T) {
	var it lbItem
	if err := json.Unmarshal([]byte(`{"listened_at":1700000000.0,"track_metadata":{"artist_name":"A","track_name":"T"}}`), &it); err != nil {
		t.Fatal(err)
	}
	if got := it.toListen("x").TS; got != 1700000000 {
		t.Fatalf("TS = %d", got)
	}
}

func TestExactArtists(t *testing.T) {
	for want, infos := range map[bool][]lbInfo{
		true:  {{ArtistNames: []string{"A", "B"}}, {SpotifyArtistIDs: []string{"a"}}},
		false: {{}, {ArtistNames: []string{"A, B"}}, {ArtistMBIDs: []string{"a", "b"}}}, // one name can be a badly tagged file
	} {
		for _, in := range infos {
			var it lbItem
			it.TrackMetadata.ArtistName, it.TrackMetadata.AdditionalInfo = "A, B", in
			if got := it.toListen("x").Exact; got != want {
				t.Errorf("%+v: exact = %v, want %v", in, got, want)
			}
		}
	}
}
