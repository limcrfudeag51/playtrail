package server

import (
	"encoding/json"
	"strings"
	"testing"

	"playtrail/internal/importers"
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

// A wrong file gets an answer someone can act on, that the page can translate, not the message of a parser.
func TestImportOfAWrongFile(t *testing.T) {
	e := newEnv(t)
	e.login()
	for file, want := range map[string]string{"{not json": importers.WrongFile, "a,b\n1,2\n": importers.WrongFile, " ": "This file is empty"} {
		rr := upload(e, "/api/v1/import/spotify", []byte(file))
		if file == " " {
			rr = upload(e, "/api/v1/import/listenbrainz", []byte(file))
		}
		var out struct {
			Error, File string
			Added       int
		}
		json.Unmarshal(rr.Body.Bytes(), &out)
		if rr.Code != 422 || out.Error != want || out.File != "x.png" {
			t.Errorf("%q: %d %+v", file, rr.Code, out)
		}
	}
	if rr := e.do("GET", "/api/v1/images", nil, nil); !strings.Contains(rr.Body.String(), `"any":false`) {
		t.Errorf("an empty library: %s", rr.Body)
	}
}
