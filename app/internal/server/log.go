package server

import (
	"io"
	"log/slog"
	"regexp"
)

// NewLog makes the server log. What you play stays out of it: names of tracks, albums and artists are dropped, and
// addresses in error messages are cut down to the host, because a lookup carries those names in its address.
// titles (PLAYTRAIL_LOG_TITLES=true) leaves everything in, to find out why a listen does not show up.
func NewLog(w io.Writer, titles bool) *slog.Logger {
	if titles {
		return slog.New(slog.NewTextHandler(w, nil))
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{ReplaceAttr: hideTitles}))
}

var urlPath = regexp.MustCompile(`(https?://[^\s"/?#]+)[^\s"]*`)

func hideTitles(_ []string, a slog.Attr) slog.Attr {
	text := a.Value.Kind() == slog.KindString || a.Value.Kind() == slog.KindAny
	switch a.Key {
	case "track", "album", "artist", "name", "found": // "found" can also be a number, which says nothing
		if text {
			return slog.Attr{}
		}
	case "err":
		if err, ok := a.Value.Any().(error); ok && err != nil {
			return slog.String(a.Key, urlPath.ReplaceAllString(err.Error(), "$1/…"))
		}
	}
	return a
}
