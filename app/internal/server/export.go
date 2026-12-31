package server

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"playtrail/internal/store"
)

// exportListens gives all listens in an open format, so nobody needs Playtrail to read or move their own history:
// a CSV table, or the JSON that ListenBrainz uses and other scrobblers import.
func (s *Server) exportListens(w http.ResponseWriter, r *http.Request) {
	var in struct{ Format string }
	if !decode(w, r, &in) {
		return
	}
	var write func(io.Writer) (row func(store.Listen) error, end func() error)
	name, kind := "playtrail-listens-"+time.Now().In(s.loc()).Format("2006-01-02"), ""
	switch in.Format {
	case "csv":
		write, name, kind = s.csvListens, name+".csv", "text/csv; charset=utf-8"
	case "json":
		write, name, kind = jsonListens, name+".json", "application/json"
	default:
		jsonErr(w, 400, "Unknown format")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	tmp, err := os.MkdirTemp(s.Cfg.DataDir, ".tmp-export-")
	if err != nil {
		s.Log.Error("export listens", "err", err)
		jsonErr(w, 500, "Exporting failed")
		return
	}
	defer os.RemoveAll(tmp)
	// to a file first: when something fails halfway you get a message instead of half a history
	f, err := os.CreateTemp(tmp, "listens")
	if err == nil {
		defer f.Close()
		b := bufio.NewWriter(f)
		row, end := write(b)
		if err = s.St.EachListen(r.Context(), row); err == nil {
			err = end()
		}
		if err == nil {
			err = b.Flush()
		}
	}
	var size int64
	if err == nil {
		size, err = f.Seek(0, io.SeekCurrent)
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		if r.Context().Err() == nil {
			s.Log.Error("export listens", "err", err)
		}
		jsonErr(w, 500, "Exporting failed")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = io.Copy(w, f)
}

// csvListens: uts, artist, track and album are named as in Last.fm exports, so tools for those read it as well.
func (s *Server) csvListens(w io.Writer) (func(store.Listen) error, func() error) {
	c := csv.NewWriter(w)
	_ = c.Write([]string{"uts", "listened_at", "artist", "track", "album", "app", "duration_seconds", "track_mbid", "album_mbid", "artist_mbids"}) // an error comes back from Flush
	return func(l store.Listen) error {
			dur := ""
			if l.Duration > 0 {
				dur = strconv.Itoa(l.Duration)
			}
			return c.Write([]string{strconv.FormatInt(l.TS, 10), time.Unix(l.TS, 0).In(s.loc()).Format(time.RFC3339),
				strings.Join(l.Artists, " · "), l.Track, l.Album, l.Client, dur, l.TrackMBID, l.AlbumMBID, strings.Trim(strings.Join(l.ArtistMBIDs, " "), " ")})
		}, func() error {
			c.Flush()
			return c.Error()
		}
}

type lbOut struct {
	ListenedAt int64 `json:"listened_at"`
	Meta       struct {
		Artist string `json:"artist_name"`
		Track  string `json:"track_name"`
		Album  string `json:"release_name,omitempty"`
		Info   struct {
			Artists     []string `json:"artist_names,omitempty"`
			ArtistMBIDs []string `json:"artist_mbids,omitempty"`
			TrackMBID   string   `json:"recording_mbid,omitempty"`
			AlbumMBID   string   `json:"release_mbid,omitempty"`
			DurationMS  int64    `json:"duration_ms,omitempty"`
			Player      string   `json:"media_player,omitempty"`
			Client      string   `json:"submission_client"`
		} `json:"additional_info"`
	} `json:"track_metadata"`
}

// jsonListens is one list with a listen per line, so it opens anywhere and is easy to work through line by line.
func jsonListens(w io.Writer) (func(store.Listen) error, func() error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // "&" stays "&"
	sep := "[\n"
	return func(l store.Listen) error {
			var o lbOut
			o.ListenedAt = l.TS
			o.Meta.Artist, o.Meta.Track, o.Meta.Album = strings.Join(l.Artists, ", "), l.Track, l.Album
			i := &o.Meta.Info
			i.Artists, i.TrackMBID, i.AlbumMBID, i.DurationMS, i.Player, i.Client = l.Artists, l.TrackMBID, l.AlbumMBID, int64(l.Duration)*1000, l.Client, "Playtrail"
			if !slices.Contains(l.ArtistMBIDs, "") { // only a full list says which id belongs to which artist
				i.ArtistMBIDs = l.ArtistMBIDs
			}
			b.Reset()
			if err := enc.Encode(o); err != nil {
				return err
			}
			_, err := io.WriteString(w, sep+strings.TrimSuffix(b.String(), "\n"))
			sep = ",\n"
			return err
		}, func() error {
			if sep == "[\n" { // no listens at all
				_, err := io.WriteString(w, "[]\n")
				return err
			}
			_, err := io.WriteString(w, "\n]\n")
			return err
		}
}
