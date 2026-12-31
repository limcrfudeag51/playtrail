package importers

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"time"

	"playtrail/internal/store"
)

// ---------- Koito: koito_export.json from Settings → Export ----------

func init() { register(koito{}) }

type koito struct{}

func (koito) ID() string   { return "koito" }
func (koito) Name() string { return "Koito" }
func (koito) Hint() string {
	return "koito_export.json from Koito (Settings → Export → Export Data)"
}

type koitoAlias struct {
	Alias   string `json:"alias"`
	Primary bool   `json:"is_primary"`
}

type koitoListen struct {
	ListenedAt time.Time `json:"listened_at"`
	Client     string    `json:"client"`
	Track      struct {
		MBID     *string      `json:"mbid"`
		Duration int          `json:"duration"`
		Aliases  []koitoAlias `json:"aliases"`
	} `json:"track"`
	Album struct {
		MBID    *string      `json:"mbid"`
		Aliases []koitoAlias `json:"aliases"`
	} `json:"album"`
	Artists []struct {
		MBID    *string      `json:"mbid"`
		Primary bool         `json:"is_primary"`
		Aliases []koitoAlias `json:"aliases"`
	} `json:"artists"`
}

// koitoName is the name Koito shows: the primary alias, else the first one.
func koitoName(as []koitoAlias) string {
	for _, a := range as {
		if a.Primary {
			return a.Alias
		}
	}
	if len(as) > 0 {
		return as[0].Alias
	}
	return ""
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (k koitoListen) listen() store.Listen {
	l := store.Listen{Track: koitoName(k.Track.Aliases), Album: koitoName(k.Album.Aliases), TS: k.ListenedAt.Unix(),
		TrackMBID: str(k.Track.MBID), AlbumMBID: str(k.Album.MBID), Duration: k.Track.Duration, Client: strings.TrimSpace(k.Client)}
	if l.Client == "" {
		l.Client = "Koito"
	}
	var mbids []string
	for _, primary := range []bool{true, false} { // the main artists first, then the featured ones
		for _, a := range k.Artists {
			if name := koitoName(a.Aliases); a.Primary == primary && name != "" {
				l.Artists = append(l.Artists, name)
				mbids = append(mbids, str(a.MBID))
			}
		}
	}
	l.Exact = len(l.Artists) > 1 // Koito named them apart
	for _, m := range mbids {
		if m == "" { // only when every artist has one, so they stay in step with the names
			return l
		}
	}
	l.ArtistMBIDs = mbids
	return l
}

func (koito) Parse(r io.Reader, emit func(store.Listen) error, _ func(string)) error {
	br := bufio.NewReaderSize(r, 1<<20)
	if first, err := peekJSON(br); err != nil || first != '{' {
		return errFormat("expected a JSON object")
	}
	dec := json.NewDecoder(br)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errFormat("invalid JSON object")
	}
	found := false
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			return errFormat(err.Error())
		}
		if key, _ := kTok.(string); key != "listens" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return errFormat(err.Error())
			}
			continue
		}
		if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
			return errFormat("expected a list of listens")
		}
		found = true
		for dec.More() {
			var k koitoListen
			if err := dec.Decode(&k); err != nil {
				return errFormat(err.Error())
			}
			if err := emit(k.listen()); err != nil {
				return err
			}
		}
		_, _ = dec.Token()
	}
	if !found {
		return errChoose("There are no listens in this file. Choose koito_export.json")
	}
	return nil
}
