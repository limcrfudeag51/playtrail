package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"playtrail/internal/store"
)

func TestNormTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Smooth Criminal - 2012 Remaster": "smooth criminal",
		"Don’t Be Messin’ ’round":         "dont be messin round",
		"Speed Demon (2012 Remaster)":     "speed demon",
		"Bad":                             "bad",
		"Café":                            "cafe",
	} {
		if got := normTitle(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestFetchAndMatchDiscs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"media":[{"title":"","tracks":[{"title":"Bad"},{"title":"Speed Demon"}]},{"title":"Demos","tracks":[{"title":"Don’t Be Messin’ ’round"},{"title":"Speed Demon"}]}]}`))
	}))
	defer srv.Close()
	old := mbBase
	mbBase = srv.URL
	defer func() { mbBase = old }()
	ds, err := fetchDiscs(t.Context(), http.DefaultClient, "x")
	if err != nil || len(ds) != 2 {
		t.Fatalf("ds=%v err=%v", ds, err)
	}
	tracks := []store.Item{{ID: 1, Title: "Bad"}, {ID: 2, Title: "Speed Demon - 2012 Remaster"}, {ID: 3, Title: "Speed Demon"}, {ID: 4, Title: "Don't Be Messin' 'round"}, {ID: 5, Title: "Unknown"}}
	got := matchDiscs(tracks, ds)
	if len(got) != 3 || got[0].N != 1 || len(got[0].IDs) != 2 || got[1].N != 2 || len(got[1].IDs) != 2 || got[2].N != 0 || got[2].IDs[0] != 5 {
		t.Fatalf("got %+v", got)
	}
	if matchDiscs(tracks, ds[:1]) != nil {
		t.Fatal("single disc must give nil")
	}
}
