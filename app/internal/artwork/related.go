package artwork

import (
	"context"
	"fmt"

	"playtrail/internal/egress"
)

// Related asks Deezer which artists it finds related to this one, the closest first; none when Deezer is switched off
// or does not know the artist.
func (f *Fetcher) Related(ctx context.Context, artist string) ([]string, error) {
	ctx = egress.To(f.gated(ctx), "deezer")
	for _, src := range f.Sources {
		if d, ok := src.(*deezer); ok && !egress.Off(ctx, d.ID()) {
			return d.related(ctx, artist)
		}
	}
	return nil, nil
}

func (d *deezer) related(ctx context.Context, artist string) (out []string, err error) {
	hits, err := d.search(ctx, "artist", artist)
	for _, h := range hits {
		if !same(artist, h.Name) {
			continue
		}
		var r struct{ Data []dzHit }
		err = d.get(ctx, fmt.Sprintf("/artist/%d/related?limit=20", h.ID), &r)
		for _, a := range r.Data {
			out = append(out, a.Name)
		}
		break
	}
	return out, err
}
