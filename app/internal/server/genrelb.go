package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// ListenBrainz gives the genres MusicBrainz users voted for. It needs no account, but only knows artists by their
// MusicBrainz id, so MusicBrainz is asked for that first.

const genreSongs = 3 // that tell one artist from another with the same name

func lbGenresNeed(s *Server) string {
	if !s.May(lbFollow.path) {
		return offMsg
	}
	if s.Art == nil || !s.Art.KnowsArtists() || !s.May("musicbrainz") {
		return "This needs MusicBrainz, which is switched off in Settings → Privacy or on the server."
	}
	return ""
}

func lbTags(s *Server, ctx context.Context, a store.Item) ([]genreTag, error) {
	id, songs, err := s.St.ArtistClues(a.ID, genreSongs)
	if err != nil {
		return nil, err
	}
	if uuid.Validate(id) != nil {
		if id, err = s.Art.ArtistMBID(ctx, a.Title, songs); err != nil || id == "" {
			return nil, err
		}
	}
	res, err := s.getJSON(egress.To(ctx, "listenbrainz"), lbAPI+"/metadata/artist/?inc=tag&artist_mbids="+url.QueryEscape(id))
	if err != nil {
		return nil, errors.New("Could not reach ListenBrainz.")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	switch {
	case err != nil:
		return nil, errors.New("Could not reach ListenBrainz.")
	case isWebPage(raw):
		return nil, errLBCheck
	case res.StatusCode == http.StatusNotFound:
		return nil, nil
	case res.StatusCode != http.StatusOK:
		return nil, errLBBusy
	}
	var found []struct {
		Tag struct {
			Artist []struct {
				Tag   string `json:"tag"`
				Count int    `json:"count"`
				Genre string `json:"genre_mbid"` // only on a tag that is a genre
			} `json:"artist"`
		} `json:"tag"`
	}
	if err := json.Unmarshal(raw, &found); err != nil {
		return nil, errors.New("ListenBrainz sent something Playtrail could not read.")
	}
	var tags []genreTag
	most := 1
	for _, f := range found {
		for _, t := range f.Tag.Artist {
			if t.Genre != "" {
				tags = append(tags, genreTag{Name: t.Tag, Count: json.Number(strconv.Itoa(t.Count))})
				most = max(most, t.Count)
			}
		}
	}
	for i, t := range tags { // votes, made to look like the 0 to 100 of Last.fm
		n, _ := t.Count.Int64()
		tags[i].Count = json.Number(strconv.FormatInt(n*100/int64(most), 10))
	}
	slices.SortStableFunc(tags, func(a, b genreTag) int {
		x, _ := a.Count.Int64()
		y, _ := b.Count.Int64()
		return int(y - x)
	})
	return tags, nil
}
