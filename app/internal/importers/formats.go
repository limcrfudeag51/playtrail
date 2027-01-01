package importers

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/store"
)

// FormatError means that this is not the file an importer wanted. Say is for the person who chose it, the rest for the log.
type FormatError struct{ Detail, Say string }

func (e *FormatError) Error() string { return "unknown file format: " + e.Detail }

// WrongFile is what a FormatError says when nothing more helpful is known.
const WrongFile = "This is not an export this source can read. Check the source and the file"

func errFormat(detail string) error { return &FormatError{detail, WrongFile} }

// errChoose is for a file that is recognised but not the right one: say tells which one to choose.
func errChoose(say string) error { return &FormatError{say, say} }

func init() {
	register(listenbrainz{})
	register(lastfm{})
	register(maloja{})
	register(tidal{})
}

// ---------- ListenBrainz export: JSON list or JSON lines of {listened_at, track_metadata} ----------

type listenbrainz struct{}

func (listenbrainz) ID() string   { return "listenbrainz" }
func (listenbrainz) Name() string { return "ListenBrainz" }
func (listenbrainz) Hint() string {
	return "JSON export of your listens (ListenBrainz → Settings → Export data)"
}

type lbRow struct {
	ListenedAt float64 `json:"listened_at"` // some exports write 1700000000.0
	Meta       struct {
		Artist  string `json:"artist_name"`
		Track   string `json:"track_name"`
		Release string `json:"release_name"`
		Info    struct {
			DurationMS float64  `json:"duration_ms"`
			Duration   float64  `json:"duration"`
			Artists    []string `json:"artist_mbids"`
			Names      []string `json:"artist_names"` // tells "Tyler, The Creator" from two artists
			Player     string   `json:"media_player"`
			Client     string   `json:"submission_client"` // "Playtrail": our own export
			Recording  string   `json:"recording_mbid"`
			Release    string   `json:"release_mbid"`
		} `json:"additional_info"`
	} `json:"track_metadata"`
}

func (listenbrainz) Parse(r io.Reader, emit func(store.Listen) error, _ func(string)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	dec := json.NewDecoder(br)
	handle := func(row lbRow) error {
		d := int(row.Meta.Info.Duration)
		if row.Meta.Info.DurationMS > 0 {
			d = int(row.Meta.Info.DurationMS / 1000)
		}
		artists, app := row.Meta.Info.Names, strings.TrimSpace(row.Meta.Info.Player)
		if len(artists) == 0 {
			artists = split(row.Meta.Artist)
		}
		if app == "" {
			app = "listenbrainz"
		}
		return emit(store.Listen{Artists: artists, Exact: len(row.Meta.Info.Names) > 1, ArtistMBIDs: row.Meta.Info.Artists, Track: row.Meta.Track, Album: row.Meta.Release,
			TrackMBID: row.Meta.Info.Recording, AlbumMBID: row.Meta.Info.Release, TS: int64(row.ListenedAt), Client: app, Duration: d,
			Own: row.Meta.Info.Client == "Playtrail"})
	}
	first, err := peekJSON(br)
	if err != nil {
		return errChoose("This file is empty")
	}
	if first == '[' {
		dec.Token()
	}
	for dec.More() {
		var row lbRow
		if err := dec.Decode(&row); err != nil {
			return errFormat(err.Error())
		}
		if err := handle(row); err != nil {
			return err
		}
	}
	return nil
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, " · ") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ---------- Last.fm: CSV (uts/utc_time, artist, album, track) or JSON from the Last.fm API ----------

type lastfm struct{}

func (lastfm) ID() string   { return "lastfm" }
func (lastfm) Name() string { return "Last.fm" }
func (lastfm) Hint() string {
	return "CSV or JSON export of your scrobbles (e.g. from lastfm.ghan.nl or benjaminbenben.com/lastfm-to-csv)"
}

func (lastfm) Parse(r io.Reader, emit func(store.Listen) error, _ func(string)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	first, err := peekJSON(br)
	if err != nil {
		return errChoose("This file is empty")
	}
	if first == '{' || first == '[' {
		return lastfmJSONStream(br, first, emit)
	}
	return lastfmCSV(br, emit)
}

// csvWithHead opens a forgiving CSV reader and maps each column name (lower case, without BOM) to its index.
func csvWithHead(r io.Reader) (*csv.Reader, map[string]int, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	head, err := cr.Read()
	if err != nil {
		return nil, nil, errChoose("This file is empty")
	}
	idx := map[string]int{}
	for i, h := range head {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\xef\xbb\xbf")))] = i
	}
	return cr, idx, nil
}

func lastfmCSV(r io.Reader, emit func(store.Listen) error) error {
	cr, idx, err := csvWithHead(r)
	if err != nil {
		return err
	}
	col := func(row []string, names ...string) string {
		for _, n := range names {
			if i, ok := idx[n]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	if _, ok := idx["track"]; !ok {
		if _, ok := idx["track_name"]; !ok {
			return errFormat("columns 'artist', 'track' and 'uts' not found")
		}
	}
	for {
		row, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errFormat(err.Error())
		}
		ts, _ := strconv.ParseInt(col(row, "uts", "timestamp"), 10, 64)
		if ts == 0 {
			if t, err := time.Parse("02 Jan 2006, 15:04", col(row, "utc_time")); err == nil {
				ts = t.Unix()
			}
		}
		if err := emit(store.Listen{Artists: split(col(row, "artist", "artist_name")), ArtistMBIDs: nil, Track: col(row, "track", "track_name"),
			Album: col(row, "album", "album_name"), AlbumMBID: col(row, "album_mbid"), TrackMBID: col(row, "track_mbid"), TS: ts, Client: "lastfm"}); err != nil {
			return err
		}
	}
}

type lfmTrack struct {
	Artist any `json:"artist"`
	Album  any `json:"album"`
	Name   string
	Track  string `json:"track"`
	UTS    any    `json:"uts"`
	Date   struct {
		UTS any `json:"uts"`
	} `json:"date"`
}

func textOf(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		if t, ok := x["#text"].(string); ok {
			return t
		}
		if t, ok := x["name"].(string); ok {
			return t
		}
	}
	return ""
}

func intOf(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}

func lastfmJSONStream(r io.Reader, first byte, emit func(store.Listen) error) error {
	dec := json.NewDecoder(r)
	emitTrack := func(t lfmTrack) error {
		name := t.Name
		if name == "" {
			name = t.Track
		}
		ts := intOf(t.UTS)
		if ts == 0 {
			ts = intOf(t.Date.UTS)
		}
		return emit(store.Listen{Artists: split(textOf(t.Artist)), Track: name, Album: textOf(t.Album), TS: ts, Client: "lastfm"})
	}
	readArray := func() error {
		tok, err := dec.Token()
		if err != nil {
			return errFormat(err.Error())
		}
		if d, ok := tok.(json.Delim); ok && d == '{' {
			return errFormat("expected a list of tracks")
		} else if !ok || d != '[' {
			return errFormat("expected a list of tracks")
		}
		for dec.More() {
			var t lfmTrack
			if err := dec.Decode(&t); err != nil {
				return errFormat(err.Error())
			}
			if err := emitTrack(t); err != nil {
				return err
			}
		}
		_, _ = dec.Token()
		return nil
	}
	if first == '[' {
		return readArray()
	}
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return errFormat("invalid JSON object")
	}
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			return errFormat(err.Error())
		}
		key, _ := kTok.(string)
		switch key {
		case "tracks":
			if err := readArray(); err != nil {
				return err
			}
		case "recenttracks":
			subTok, err := dec.Token()
			if err != nil || subTok != json.Delim('{') {
				return errFormat("invalid recenttracks object")
			}
			for dec.More() {
				skTok, err := dec.Token()
				if err != nil {
					return errFormat(err.Error())
				}
				if sk, _ := skTok.(string); sk == "track" {
					if err := readArray(); err != nil {
						return err
					}
				} else {
					var skip json.RawMessage
					if err := dec.Decode(&skip); err != nil {
						return errFormat(err.Error())
					}
				}
			}
			_, _ = dec.Token()
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return errFormat(err.Error())
			}
		}
	}
	return nil
}

// ---------- Maloja export ----------

type maloja struct{}

func (maloja) ID() string   { return "maloja" }
func (maloja) Name() string { return "Maloja" }
func (maloja) Hint() string { return "JSON export from Maloja (Admin → Export scrobbles)" }

type malojaScrobble struct {
	Time  int64 `json:"time"`
	Track struct {
		Artists []string `json:"artists"`
		Title   string   `json:"title"`
		Album   *struct {
			Title string `json:"albumtitle"`
		} `json:"album"`
	} `json:"track"`
	Duration int    `json:"duration"`
	Origin   string `json:"origin"`
}

func (maloja) Parse(r io.Reader, emit func(store.Listen) error, _ func(string)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	first, err := peekJSON(br)
	if err != nil || first != '{' {
		return errFormat("expected a JSON object")
	}
	dec := json.NewDecoder(br)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errFormat("invalid JSON object")
	}
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			return errFormat(err.Error())
		}
		if key, _ := kTok.(string); key == "scrobbles" {
			arrTok, err := dec.Token()
			if err != nil || arrTok != json.Delim('[') {
				return errFormat("expected a list of scrobbles")
			}
			for dec.More() {
				var s malojaScrobble
				if err := dec.Decode(&s); err != nil {
					return errFormat(err.Error())
				}
				album := ""
				if s.Track.Album != nil {
					album = s.Track.Album.Title
				}
				if err := emit(store.Listen{Artists: s.Track.Artists, Exact: len(s.Track.Artists) > 1, Track: s.Track.Title, Album: album, TS: s.Time, Client: "maloja", Duration: s.Duration}); err != nil {
					return err
				}
			}
			_, _ = dec.Token()
		} else {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return errFormat(err.Error())
			}
		}
	}
	return nil
}

// ---------- Tidal streaming history CSV ----------

type tidal struct{}

func (tidal) ID() string   { return "tidal" }
func (tidal) Name() string { return "Tidal" }
func (tidal) Hint() string { return "streaming.csv from your Tidal data download" }

func (tidal) Parse(r io.Reader, emit func(store.Listen) error, leave func(why string)) error {
	cr, idx, err := csvWithHead(r)
	if err != nil {
		return err
	}
	for _, need := range []string{"artist_name", "track_title", "entry_date"} {
		if _, ok := idx[need]; !ok {
			return errFormat("column " + need + " is missing")
		}
	}
	get := func(row []string, k string) string {
		if i, ok := idx[k]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	for {
		row, err := cr.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errFormat(err.Error())
		}
		if pt := get(row, "product_type"); pt != "" && pt != "TRACK" {
			leave(NoMusic)
			continue
		}
		t, err := time.Parse(time.RFC3339, get(row, "entry_date"))
		if err != nil {
			leave(Incomplete)
			continue
		}
		ms, _ := strconv.ParseFloat(get(row, "stream_duration_ms"), 64)
		if err := emit(store.Listen{Artists: split(get(row, "artist_name")), Track: get(row, "track_title"), Album: get(row, "album_title"),
			TS: t.Unix(), Client: "tidal", Duration: int(ms / 1000)}); err != nil {
			return err
		}
	}
}

// peekJSON skips a BOM and whitespace and returns the first real byte without consuming it.
func peekJSON(br *bufio.Reader) (byte, error) {
	if b, _ := br.Peek(3); bytes.Equal(b, []byte{0xEF, 0xBB, 0xBF}) {
		br.Discard(3)
	}
	for {
		b, err := br.Peek(1)
		if err != nil {
			return 0, err
		}
		if b[0] != ' ' && b[0] != '\n' && b[0] != '\r' && b[0] != '\t' {
			return b[0], nil
		}
		br.Discard(1)
	}
}
