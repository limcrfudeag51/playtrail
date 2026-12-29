package artwork

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"playtrail/internal/store"
)

// Deezer gives the cover of an album as the picture of an artist without a photo.
func TestDeezerAlbumCoverIsNoArtistPhoto(t *testing.T) {
	const picture = "https://cdn-images.dzcdn.net/images/artist/%s/1000x1000-000000-80-0-0.jpg"
	for id, want := range map[string]string{"photo": fmt.Sprintf(picture, "photo"), "cover": "", "": ""} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/search/artist":
				fmt.Fprintf(w, `{"data":[{"id":7,"name":"Band","picture_xl":%q}]}`, fmt.Sprintf(picture, id))
			case "/artist/7/albums":
				fmt.Fprint(w, `{"data":[{"md5_image":"other"},{"md5_image":"cover"},{"md5_image":""}]}`)
			default:
				http.NotFound(w, r)
			}
		}))
		d := &deezer{base: srv.URL, hc: srv.Client()}
		got, err := d.Find(t.Context(), "artist", store.Missing{Name: "Band"})
		srv.Close()
		if err != nil || got != want {
			t.Errorf("%q: got %q, %v", id, got, err)
		}
	}
}
