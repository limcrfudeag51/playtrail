package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
	"playtrail/internal/store"
	"playtrail/internal/textnorm"
)

// mbBase is overridable in tests.
var mbBase = "https://musicbrainz.org/ws/2"

// Disc lists which of an album's tracks (by id) sit on one disc; N 0 collects tracks that matched no disc.
type Disc struct {
	N     int     `json:"n"`
	Title string  `json:"title,omitempty"`
	IDs   []int64 `json:"ids"`
}

type albumOut struct {
	*store.Album
	Discs []Disc `json:"discs,omitempty"`
}

type mbDisc struct {
	Title  string   `json:"title"`
	Tracks []string `json:"tracks"` // normalised titles, in disc order
}

type mbCache struct {
	At    int64    `json:"at"`
	Discs []mbDisc `json:"discs"`
}

var (
	mbMu   sync.Mutex
	mbNext time.Time
	noiseT = regexp.MustCompile(`\s*[(\[][^)\]]*(remaster|version|mix|edit|deluxe|bonus|demo|live)[^)\]]*[)\]]|\s+-\s+[^-]*(remaster|version|mix|edit)[^-]*$`)
	puncT  = regexp.MustCompile(`[^\p{L}\p{N} ]+`)
)

func normTitle(s string) string {
	s = textnorm.FoldAccents(strings.NewReplacer("’", "'", "‘", "'").Replace(strings.ToLower(s)))
	s = noiseT.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(puncT.ReplaceAllString(s, "")), " ")
}

// triggerDiscs starts an asynchronous disc lookup for an album if missing/stale, deduplicated per album id.
func (s *Server) triggerDiscs(id int64) {
	if s.Art == nil || !s.May("musicbrainz") {
		return
	}
	var mbid string
	if s.St.DB.QueryRow(`SELECT coalesce(mbid,'') FROM albums WHERE id=?`, id).Scan(&mbid) != nil || mbid == "" {
		return
	}
	key := fmt.Sprintf("discs:%d", id)
	var c mbCache
	_ = json.Unmarshal([]byte(s.St.Setting(key, "")), &c)
	if c.At != 0 && time.Since(time.Unix(c.At, 0)) <= 30*24*time.Hour {
		return
	}
	s.discMu.Lock()
	if s.discFlight[id] {
		s.discMu.Unlock()
		return
	}
	s.discFlight[id] = true
	s.discMu.Unlock()
	s.jobs.Go(func() {
		defer func() {
			s.discMu.Lock()
			delete(s.discFlight, id)
			s.discMu.Unlock()
		}()
		s.ensureDiscs(id)
	})
}

// ensureDiscs asks MusicBrainz for the disc layout of an album (by its release id) when that is not known yet.
// The answer, also "single disc" and failures, is remembered so MusicBrainz is asked once per album.
func (s *Server) ensureDiscs(id int64) {
	if s.Art == nil || !s.May("musicbrainz") { // off: remember nothing, so the album is still looked up once it is on
		return
	}
	var mbid, title string
	if s.St.DB.QueryRow(`SELECT coalesce(mbid,''),title FROM albums WHERE id=?`, id).Scan(&mbid, &title) != nil || mbid == "" {
		return
	}
	key := fmt.Sprintf("discs:%d", id)
	var c mbCache
	json.Unmarshal([]byte(s.St.Setting(key, "")), &c)
	if c.At != 0 && time.Since(time.Unix(c.At, 0)) <= 30*24*time.Hour {
		return
	}
	ds, err := fetchDiscs(s.Ctx(), s.HTTP, mbid)
	if err != nil { // network trouble: try again in an hour, not at every page view
		if s.Ctx().Err() != nil {
			return
		}
		c = mbCache{At: time.Now().Add(-30*24*time.Hour + time.Hour).Unix()}
		s.Log.Warn("fetching discs failed", "album", title, "err", err)
	} else {
		c = mbCache{At: time.Now().Unix(), Discs: ds}
	}
	if b, err := json.Marshal(c); err == nil {
		s.St.SetSetting(key, string(b))
		s.Changed() // a cached page for this album may lack the discs
	}
}

// albumDiscs reads the remembered layout (no network) and puts the album's tracks on their discs.
func (s *Server) albumDiscs(al *store.Album) []Disc {
	var c mbCache
	if json.Unmarshal([]byte(s.St.Setting(fmt.Sprintf("discs:%d", al.ID), "")), &c) != nil {
		return nil
	}
	return matchDiscs(al.Tracks, c.Discs)
}

func fetchDiscs(parent context.Context, hc *http.Client, mbid string) ([]mbDisc, error) {
	mbMu.Lock()
	wait := time.Until(mbNext)
	if wait > 0 {
		mbNext = mbNext.Add(1100 * time.Millisecond)
	} else {
		mbNext = time.Now().Add(1100 * time.Millisecond)
	}
	mbMu.Unlock()
	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-parent.Done():
			t.Stop()
			return nil, parent.Err()
		case <-t.C:
		}
	}
	ctx, cancel := context.WithTimeout(egress.To(parent, "musicbrainz"), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mbBase+"/release/"+url.PathEscape(mbid)+"?inc=recordings&fmt=json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil // not a release id: nothing to show
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("musicbrainz: status %d", resp.StatusCode)
	}
	var r struct {
		Media []struct {
			Title  string `json:"title"`
			Tracks []struct {
				Title string `json:"title"`
			} `json:"tracks"`
		} `json:"media"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if len(r.Media) < 2 {
		return nil, nil
	}
	out := make([]mbDisc, len(r.Media))
	for i, m := range r.Media {
		out[i].Title = m.Title
		for _, t := range m.Tracks {
			out[i].Tracks = append(out[i].Tracks, normTitle(t.Title))
		}
	}
	return out, nil
}

// matchDiscs puts each track on the first disc that still has an unused entry with the same title (a title on
// several discs is used once per disc); tracks that match nothing end up in disc 0.
func matchDiscs(tracks []store.Item, discs []mbDisc) []Disc {
	if len(discs) < 2 {
		return nil
	}
	used := make([][]bool, len(discs))
	out := make([]Disc, len(discs))
	for i, d := range discs {
		used[i] = make([]bool, len(d.Tracks))
		out[i] = Disc{N: i + 1, Title: d.Title, IDs: []int64{}}
	}
	rest := Disc{IDs: []int64{}}
	for _, t := range tracks {
		k, placed := normTitle(t.Title), false
		for pass := 0; pass < 2 && !placed; pass++ { // pass 1 reuses an entry that was taken already
			for i, d := range discs {
				for j, name := range d.Tracks {
					if name == k && (pass == 1 || !used[i][j]) {
						used[i][j] = true
						out[i].IDs = append(out[i].IDs, t.ID)
						placed = true
						break
					}
				}
				if placed {
					break
				}
			}
		}
		if !placed {
			rest.IDs = append(rest.IDs, t.ID)
		}
	}
	kept := out[:0]
	for _, d := range out {
		if len(d.IDs) > 0 {
			kept = append(kept, d)
		}
	}
	if len(rest.IDs) > 0 {
		kept = append(kept, rest)
	}
	if len(kept) < 2 {
		return nil
	}
	return kept
}
