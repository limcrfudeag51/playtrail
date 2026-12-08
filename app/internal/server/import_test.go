package server

import (
	"strings"
	"testing"
)

func TestImportBatchAndCounts(t *testing.T) {
	e := newEnv(t)
	e.login()
	tok := e.token()
	body := `{"listen_type":"import","payload":[
		{"listened_at":1700000000,"track_metadata":{"artist_name":"Test Band","track_name":"One"}},
		{"listened_at":1700000300,"track_metadata":{"artist_name":"Test Band","track_name":"Two"}}]}`
	for range 2 { // the second time adds nothing: same listens
		rr := e.do("POST", "/apis/listenbrainz/1/submit-listens", strings.NewReader(body),
			map[string]string{"Authorization": "Token " + tok, "Content-Type": "application/json"})
		if rr.Code != 200 {
			t.Fatalf("import: %d %s", rr.Code, rr.Body)
		}
	}
	rr := e.do("GET", "/api/v1/counts", nil, map[string]string{"X-Playtrail": "1"})
	if !strings.Contains(rr.Body.String(), `"listens":2`) || !strings.Contains(rr.Body.String(), `"tracks":2`) {
		t.Fatalf("counts: %d %s", rr.Code, rr.Body)
	}
}
