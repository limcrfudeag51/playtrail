package importers

import (
	"encoding/json"
	"io"
	"time"

	"playtrail/internal/store"
)

type spotify struct{}

func init() { register(spotify{}) }

func (spotify) ID() string   { return "spotify" }
func (spotify) Name() string { return "Spotify" }
func (spotify) Hint() string {
	return "Streaming_History_Audio_*.json from your Spotify data download"
}

type spotifyRow struct {
	TS       string `json:"ts"`
	MsPlayed int64  `json:"ms_played"`
	Track    string `json:"master_metadata_track_name"`
	Artist   string `json:"master_metadata_album_artist_name"`
	Album    string `json:"master_metadata_album_album_name"`
}

// Parse skips podcasts (no track name) and plays under 30 s, the same threshold Spotify uses for a "stream".
// The timestamp is Spotify's own "ts" (when playback ended), kept as-is so re-imports match earlier imports.
func (spotify) Parse(r io.Reader, emit func(store.Listen) error, leave func(why string)) error {
	dec := json.NewDecoder(r)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return errFormat("expected a JSON list")
	}
	for dec.More() {
		var row spotifyRow
		if err := dec.Decode(&row); err != nil {
			return errFormat(err.Error())
		}
		if row.MsPlayed < 30000 {
			leave(TooShort)
			continue
		}
		if row.Track == "" {
			leave(NoMusic)
			continue
		}
		t, err := time.Parse(time.RFC3339, row.TS)
		if err != nil || row.Artist == "" {
			leave(Incomplete)
			continue
		}
		if err := emit(store.Listen{Artists: []string{row.Artist}, Exact: true, Track: row.Track, Album: row.Album, TS: t.Unix(),
			Client: "spotify", Duration: int(row.MsPlayed / 1000)}); err != nil {
			return err
		}
	}
	return nil
}
