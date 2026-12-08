package server

import (
	"encoding/json"
	"testing"
)

func TestLbService(t *testing.T) {
	for _, c := range []struct{ name, info, want string }{
		// what multi-scrobbler sends for a Spotify track from ListenBrainz
		{"spotify via lz", `{"submission_client":"multi-scrobbler","music_service":"spotify.com","music_service_name":"listenbrainz"}`, "Spotify"},
		// a Last.fm track from ListenBrainz: the app itself is unknown
		{"lastfm via lz", `{"submission_client":"multi-scrobbler","music_service_name":"ListenBrainz lastfm importer v2"}`, "Last.fm"},
		{"only url", `{"submission_client":"multi-scrobbler","origin_url":"https://tidal.com/browse/track/1"}`, "Tidal"},
		{"only name", `{"submission_client":"multi-scrobbler","music_service_name":"Apple Music"}`, "Apple Music"},
		{"youtube music before youtube", `{"submission_client":"multi-scrobbler","music_service":"music.youtube.com"}`, "YouTube Music"},
		{"lookalike host", `{"submission_client":"multi-scrobbler","origin_url":"https://nottidal.com/x"}`, ""},
		{"no info", `{"submission_client":"multi-scrobbler","music_service_name":"Subsonic"}`, ""},
		// an app that sends directly keeps the name of its key
		{"direct app", `{"submission_client":"Sonora","music_service":"spotify.com"}`, ""},
	} {
		var a lbInfo
		if err := json.Unmarshal([]byte(c.info), &a); err != nil {
			t.Fatal(err)
		}
		if got := lbService(a); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
