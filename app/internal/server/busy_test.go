package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestPlayersAtTheSameTime(t *testing.T) {
	e := newEnv(t)
	e.login()
	hdr := map[string]string{"Authorization": "Token " + e.token()}
	var wg sync.WaitGroup
	for c := range 3 {
		wg.Go(func() {
			for i := range 60 {
				body := fmt.Sprintf(`{"listen_type":"single","payload":[{"listened_at":%d,"track_metadata":{"artist_name":"Artist %d","track_name":"Tune %d","release_name":"Record"}}]}`, 1700000000+c*100000+i*600, c, i)
				if rr := e.do("POST", "/1/submit-listens", strings.NewReader(body), hdr); rr.Code != 200 {
					t.Errorf("player %d, listen %d: %d %s", c, i, rr.Code, rr.Body)
				}
			}
		})
	}
	wg.Wait()
	if n, _ := e.st.Count(0); n != 180 {
		t.Errorf("%d listens stored, want 180", n)
	}
}
