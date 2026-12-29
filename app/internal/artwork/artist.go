package artwork

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const longest = 2 * time.Minute // a pause of MusicBrainz that is sat out

var version = regexp.MustCompile(`\s+[(\[].*$|\s+-\s.*$`) // "(Live)", " - 2011 Remaster"

// musicBrainz is the source that asks MusicBrainz, or nil when the server does not use it.
func (f *Fetcher) musicBrainz() *caa {
	for _, s := range f.Sources {
		if c, ok := s.(*caa); ok && c.mbs {
			return c
		}
	}
	return nil
}

// KnowsArtists reports whether ArtistMBID can be used.
func (f *Fetcher) KnowsArtists() bool { return f.musicBrainz() != nil }

// ArtistMBID finds the MusicBrainz id of an artist through songs of theirs, as several artists can share a name.
// It is empty when MusicBrainz does not have them.
func (f *Fetcher) ArtistMBID(ctx context.Context, artist string, songs []string) (string, error) {
	c := f.musicBrainz()
	if c == nil || len(songs) == 0 {
		return "", nil
	}
	titles := make([]string, len(songs))
	for i, s := range songs {
		titles[i] = fmt.Sprintf(`recording:"%s"`, lucene(version.ReplaceAllString(s, "")))
	}
	q := fmt.Sprintf(`(%s) AND artist:"%s"`, strings.Join(titles, " OR "), lucene(artist))
	var r struct {
		Recordings []struct {
			Title  string
			Credit mbCredit `json:"artist-credit"`
		}
	}
	ask := func() error {
		return c.mb(f.gated(ctx), "/recording?fmt=json&limit=50&query="+url.QueryEscape(q), &r)
	}
	err := ask()
	var busy *later
	if errors.As(err, &busy) { // the other lookups ask at the same moments, so without waiting it would never be its turn
		if d := time.Until(busy.until); d > longest || !sleepCtx(ctx, d) {
			return "", err
		}
		err = ask()
	}
	if err == errNone {
		return "", nil
	} else if err != nil {
		return "", err
	}
	best, found := "", map[string]map[string]bool{} // id: the songs they have
	for _, rec := range r.Recordings {
		for _, a := range rec.Credit {
			id := a.Artist.ID
			if id == "" || plain(a.Name) != plain(artist) && plain(a.Artist.Name) != plain(artist) {
				continue
			}
			if found[id] == nil {
				found[id] = map[string]bool{}
			}
			found[id][plain(version.ReplaceAllString(rec.Title, ""))] = true
			if len(found[id]) > len(found[best]) {
				best = id
			}
		}
	}
	return best, nil
}
