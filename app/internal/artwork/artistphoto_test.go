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

// The suggestions leave that cover out as well.
func TestDeezerAlbumCoverIsNoSuggestion(t *testing.T) {
	const picture = "https://cdn-images.dzcdn.net/images/artist/%s/1000x1000-000000-80-0-0.jpg"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/artist":
			fmt.Fprintf(w, `{"data":[{"id":7,"name":"Band","picture_xl":%q},{"id":8,"name":"Band","picture_xl":%q},{"id":9,"name":"Banda","picture_xl":%q}]}`,
				fmt.Sprintf(picture, "cover"), fmt.Sprintf(picture, "photo"), fmt.Sprintf(picture, "other"))
		case "/artist/7/albums":
			fmt.Fprint(w, `{"data":[{"md5_image":"cover"}]}`)
		case "/artist/8/albums": // no answer is no reason to hide a photo
			http.Error(w, "outage", 500)
		default:
			t.Errorf("asked %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	d := &deezer{base: srv.URL, hc: srv.Client()}
	got, err := d.Suggest(t.Context(), "artist", store.Missing{Name: "Band"})
	if err != nil || len(got) != 2 || got[0].full != fmt.Sprintf(picture, "photo") || got[1].title != "Banda" {
		t.Fatalf("got %+v, %v", got, err)
	}
}
