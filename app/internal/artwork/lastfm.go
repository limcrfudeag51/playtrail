package artwork

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"playtrail/internal/store"
)

// LastFM knows the covers of albums under the names they were scrobbled with. It uses the API key of one account.
type LastFM struct {
	URL  string
	HC   *http.Client
	Key  func() string // "" while there is none
	lane lane
}

const (
	fmBusy     = 29                                 // too many requests
	fmUnknown  = 6                                  // it does not know the album
	fmNoCover  = "2a96cbd8b46e442fc41c2b86b821562f" // the grey star
	fmLargest  = 770
	fmPictures = "https://lastfm.freetls.fastly.net/i/u/"
)

var lastfmGap = 250 * time.Millisecond

func (l *LastFM) ID() string { return "lastfm" }

// Ready: without a key there is nobody to ask.
func (l *LastFM) Ready() bool { return l.Key() != "" }

// Find only handles albums: for artists Last.fm gives a grey star.
func (l *LastFM) Find(ctx context.Context, kind string, m store.Missing) (string, error) {
	a, err := l.album(ctx, kind, m)
	return a.full, err
}

func (l *LastFM) Suggest(ctx context.Context, kind string, m store.Missing) ([]candidate, error) {
	a, err := l.album(ctx, kind, m)
	if err != nil || a.full == "" {
		return nil, err
	}
	return []candidate{a}, nil
}

func (l *LastFM) album(ctx context.Context, kind string, m store.Missing) (c candidate, err error) {
	if kind != "album" || m.Artist == "" {
		return c, nil
	}
	var r struct {
		Error int
		Album struct {
			Name, Artist string
			Image        []struct {
				URL string `json:"#text"`
			}
		}
	}
	q := url.Values{"method": {"album.getInfo"}, "artist": {m.Artist}, "album": {m.Name}, "api_key": {l.Key()}, "format": {"json"}}
	if err := l.lane.get(ctx, l.HC, lastfmGap, l.URL+"?"+q.Encode(), &r); err == errNone {
		return c, nil
	} else if err != nil {
		return c, err
	}
	switch {
	case r.Error == fmUnknown:
		return c, nil
	case r.Error == fmBusy:
		return c, l.lane.pause(minPause, errors.New("last.fm: too many requests"))
	case r.Error != 0:
		return c, fmt.Errorf("last.fm: error %d", r.Error)
	}
	n := len(r.Album.Image)
	if n == 0 || r.Album.Image[n-1].URL == "" || strings.Contains(r.Album.Image[n-1].URL, fmNoCover) {
		return c, nil
	}
	// The last one is the biggest, and it can be had bigger. Without .jpg or .png it always works.
	id, _, _ := strings.Cut(path.Base(r.Album.Image[n-1].URL), ".")
	return candidate{title: r.Album.Name, artist: r.Album.Artist, px: fmLargest,
		full: fmt.Sprintf("%s%dx0/%s", fmPictures, fmLargest, id), small: fmPictures + "300x300/" + id}, nil
}
