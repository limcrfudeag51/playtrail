package egress

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type gate struct {
	off   map[string]bool
	noted []string
}

func (g *gate) May(s string) bool { return !g.off[s] }
func (g *gate) Note(s string)     { g.noted = append(g.noted, s) }

func TestOnlyAllowedRequestsLeave(t *testing.T) {
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, other.URL, http.StatusFound) // as the Cover Art Archive does
	}))
	defer first.Close()
	g := &gate{off: map[string]bool{"deezer": true}}
	hc := &http.Client{Transport: Transport{}}
	get := func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, first.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := hc.Do(req)
		if err == nil {
			res.Body.Close()
		}
		return err
	}
	for name, ctx := range map[string]context.Context{
		"no gate":      To(t.Context(), "caa"),
		"no service":   With(t.Context(), g),
		"switched off": To(With(t.Context(), g), "deezer"),
	} {
		if err := get(ctx); !errors.Is(err, ErrOff) || hits != 0 {
			t.Fatalf("%s: err=%v, %d requests left", name, err, hits)
		}
	}
	if err := get(To(With(t.Context(), g), "caa")); err != nil || hits != 2 || len(g.noted) != 2 {
		t.Fatalf("allowed: err=%v hits=%d noted=%v", err, hits, g.noted)
	}
	if !Off(With(t.Context(), g), "deezer") || Off(With(t.Context(), g), "caa") || Off(t.Context(), "caa") {
		t.Fatal("Off")
	}
}
