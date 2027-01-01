package server

import (
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"

	"playtrail/internal/store"
)

const (
	shelfSize = 12 // recommendations per shelf
	shelfMin  = 4  // a shelf with less is left out
	maxTurn   = 50
)

// suggestion is an item with what it is there for: an artist, or a year.
type suggestion struct {
	store.Item
	Why   string `json:"why,omitempty"`
	WhyID int64  `json:"whyId,omitempty"`
}

type shelf struct {
	ID    string       `json:"id"`
	Kind  string       `json:"kind"`
	Items []suggestion `json:"items"`
}

// picks are worked out once a day. Reading the whole history takes a second, so a new day starts with those of yesterday.
func (s *Server) picks() (*store.Picks, error) {
	today := time.Now().In(s.loc()).Format("2006-01-02")
	s.pickMu.Lock()
	defer s.pickMu.Unlock()
	if s.picked == nil {
		p, err := s.St.Recommend(time.Now().In(s.loc()))
		if err != nil {
			return nil, err
		}
		s.picked, s.pickDay = p, today
	}
	if s.pickDay != today {
		s.pickDay = today
		s.jobs.Go(func() {
			p, err := s.St.Recommend(time.Now().In(s.loc()))
			if err != nil {
				s.Log.Error("recommend", "err", err)
				return
			}
			s.pickMu.Lock()
			s.picked = p
			s.pickMu.Unlock()
			s.Changed()
		})
	}
	return s.picked, nil
}

// forgetPicks is for when the library was replaced: the numbers then belong to other music.
func (s *Server) forgetPicks() {
	s.pickMu.Lock()
	s.picked = nil
	s.pickMu.Unlock()
}

// draw takes n picks by chance, the better ones more often, and the same ones for the same day and turn.
func draw(from []store.Pick, n int, r *rand.Rand) []store.Pick {
	type ticket struct {
		store.Pick
		at float64
	}
	all := make([]ticket, len(from))
	for i, p := range from {
		all[i] = ticket{p, r.ExpFloat64() / p.Score}
	}
	slices.SortFunc(all, func(a, b ticket) int {
		if a.at < b.at {
			return -1
		}
		return 1
	})
	out := make([]store.Pick, 0, n)
	for _, t := range all[:min(n, len(all))] {
		out = append(out, t.Pick)
	}
	return out
}

func (s *Server) apiForYou(w http.ResponseWriter, r *http.Request) {
	turn := min(max(qInt(r, "turn", 0), 0), maxTurn)
	s.cachedJSON(w, "foryou:"+strconv.Itoa(turn), func() (any, error) {
		p, err := s.picks()
		if err != nil {
			return nil, err
		}
		now := time.Now().In(s.loc())
		chance := rand.New(rand.NewPCG(uint64(now.Year()*1000+now.YearDay()), uint64(turn)))
		shelves := []shelf{}
		add := func(sh shelf) {
			if len(sh.Items) >= shelfMin {
				shelves = append(shelves, sh)
			}
		}
		newArtists, newAlbums := s.newShelves(func(from []store.Pick) []store.Pick { return draw(from, shelfSize, chance) })
		add(newArtists)
		for _, x := range []struct {
			id, kind string
			from     []store.Pick
		}{{"artists", "artist", p.Artists}, {"albums", "album", p.Albums}, {"season", "album", p.Season}, {"deeper", "album", p.Deeper}, {"tracks", "track", p.Tracks}} {
			items, err := s.shelfItems(x.kind, x.id == "season", draw(x.from, shelfSize, chance))
			if err != nil {
				return nil, err
			}
			add(shelf{x.id, x.kind, items})
			if x.id == "artists" {
				add(newAlbums)
			}
		}
		return map[string]any{"shelves": shelves, "ai": s.aiPicks()}, nil
	})
}

// suggestions turns picks into items with a name for why each is there.
func (s *Server) shelfItems(kind string, years bool, picks []store.Pick) ([]suggestion, error) {
	var ids, whys []int64
	for _, p := range picks {
		ids, whys = append(ids, p.ID), append(whys, p.Why)
	}
	items, err := s.shown(kind)(s.St.ItemsByID(kind, ids))
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	if !years {
		because, err := s.St.ItemsByID("artist", whys)
		if err != nil {
			return nil, err
		}
		for _, a := range because {
			names[a.ID] = a.Title
		}
	}
	out := make([]suggestion, 0, len(items))
	for _, it := range items {
		why := picks[slices.Index(ids, it.ID)].Why
		if years {
			out = append(out, suggestion{Item: it, Why: strconv.FormatInt(why, 10)})
			continue
		}
		if names[why] == "" {
			why = 0
		}
		out = append(out, suggestion{it, names[why], why})
	}
	return out, nil
}

// shown passes a list on, and has the pictures that are missing in it looked up first.
func (s *Server) shown(kind string) func([]store.Item, error) ([]store.Item, error) {
	return func(items []store.Item, err error) ([]store.Item, error) {
		var ids []int64
		for _, it := range items {
			if it.Image != "" {
				continue
			}
			if kind == "artist" {
				ids = append(ids, it.ID)
			} else if it.AlbumID != 0 { // a track shows the cover of its album
				ids = append(ids, it.AlbumID)
			}
		}
		if len(ids) > 0 && s.Art != nil {
			s.Art.Want(map[bool]string{true: "artist", false: "album"}[kind == "artist"], ids...)
		}
		return items, err
	}
}
