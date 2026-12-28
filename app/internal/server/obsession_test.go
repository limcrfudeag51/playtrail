package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestObsession(t *testing.T) {
	e := newEnv(t)
	e.login()
	play := func(track string, daysAgo, times int) {
		for i := range times {
			ts := e.srv.startOfDay(time.Now()).AddDate(0, 0, -daysAgo).Unix() + int64(i)*60
			if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{"Paper Kites"}, Album: "Harbour", Track: track, TS: ts, Client: "Player"}); !ok || err != nil {
				t.Fatalf("listen: %v", err)
			}
		}
		e.srv.Changed()
	}
	read := func(method, body string) (v obsessionView) {
		t.Helper()
		r := e.do(method, "/api/v1/obsession", strings.NewReader(body), map[string]string{"X-Playtrail": "1"})
		if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil || r.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, body, r.Code, r.Body.String())
		}
		return v
	}
	title := func(v obsessionView) string {
		if v.Item == nil {
			return ""
		}
		return v.Item.Title
	}
	play("Old favourite", 15, 9) // the day before the window
	play("Twice", 1, 2)
	if v := read("GET", ""); !v.On || v.Item != nil {
		t.Fatalf("2 plays are no obsession: %+v", v)
	}
	play("Lighthouse", 14, 4)
	play("Today", 0, 8) // counts from tomorrow on, so the song does not change during the day
	v := read("GET", "")
	if title(v) != "Lighthouse" || v.Picked || v.Item.Count != 4 {
		t.Fatalf("from the listening: %+v", v)
	}
	old, err := e.st.Top("track", 0, 1, 0)
	if err != nil || old[0].Title != "Old favourite" {
		t.Fatalf("%v %+v", err, old)
	}
	if v = read("POST", fmt.Sprintf(`{"track":%d}`, old[0].ID)); title(v) != "Old favourite" || !v.Picked || v.Until != 0 {
		t.Fatalf("picked until changed: %+v", v)
	}
	if v = read("POST", fmt.Sprintf(`{"track":%d,"days":7}`, old[0].ID)); v.Days != 7 || v.Until <= time.Now().Unix() {
		t.Fatalf("picked for a week: %+v", v)
	}
	if v = read("POST", `{"on":false}`); v.On || v.Item != nil {
		t.Fatalf("switched off: %+v", v)
	}
	if v = read("POST", `{"on":true}`); title(v) != "Old favourite" || v.Days != 7 {
		t.Fatalf("back on, the picked song must still be there: %+v", v)
	}
	if err := e.st.SetSetting(obsessionKey, fmt.Sprintf(`{"track":%d,"days":7,"until":%d}`, old[0].ID, time.Now().Unix()-1)); err != nil {
		t.Fatal(err)
	}
	if v = read("GET", ""); title(v) != "Lighthouse" || v.Picked {
		t.Fatalf("after its time: %+v", v)
	}
	read("POST", fmt.Sprintf(`{"track":%d}`, old[0].ID))
	if v = read("POST", `{"track":0}`); title(v) != "Lighthouse" {
		t.Fatalf("back to the listening: %+v", v)
	}
	for body, want := range map[string]int{`{"track":99999}`: 404, `{"track":1,"days":-1}`: 400, `{"track":1,"days":366}`: 400, `nope`: 400} {
		if r := e.do("POST", "/api/v1/obsession", strings.NewReader(body), map[string]string{"X-Playtrail": "1"}); r.Code != want {
			t.Errorf("%s: %d, want %d", body, r.Code, want)
		}
	}
}

func TestObsessionNeedsLogin(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	for _, method := range []string{"GET", "POST"} {
		if code, _, _ := call(h, method, "/api/v1/obsession", `{"on":false}`, "", ""); code != 401 {
			t.Errorf("%s without login on a private profile: %d, want 401", method, code)
		}
	}
}
