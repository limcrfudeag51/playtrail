package server

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"playtrail/internal/store"
)

func TestHomeGrids(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	_, _, admin := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	grids := func(cookie string) *homeGrids {
		_, body, _ := call(h, "GET", "/api/v1/me", "", cookie, "")
		var me struct{ Grids *homeGrids }
		if err := json.Unmarshal([]byte(body), &me); err != nil {
			t.Fatal(err)
		}
		return me.Grids
	}
	set := func(cookie, body string) int {
		code, _, _ := call(h, "POST", "/api/v1/home-grids", body, cookie, "")
		return code
	}
	if g := grids(admin); g == nil || g.Artist.On || g.Album.On || g.Artist.Amount != 8 {
		t.Fatalf("Home must stay as it was until someone switches a grid on: %+v", g)
	}
	if code := set("", `{"gap":true}`); code != 401 {
		t.Fatalf("without login: %d, want 401", code)
	}
	if code := set(admin, `{"artist":{"on":true,"amount":37,"columns":5,"layout":"mix","period":"quarter"}}`); code != 200 {
		t.Fatalf("saving: %d", code)
	}
	if code := set(admin, `{"album":{"on":true}}`); code != 200 {
		t.Fatalf("saving one value: %d", code)
	}
	want := homeGrid{On: true, Amount: 37, Columns: 5, Layout: "mix", Period: "quarter"}
	if g := grids(admin); g.Artist != want || !g.Album.On || g.Album.Amount != 8 || !g.Names {
		t.Fatalf("what is not sent must stay: %+v", g)
	}
	for _, bad := range []string{`{"artist":{"amount":0}}`, `{"artist":{"amount":201}}`, `{"album":{"columns":1}}`, `{"album":{"layout":"x"}}`, `{"album":{"period":"x"}}`, `nope`} {
		if code := set(admin, bad); code != 400 || grids(admin).Artist != want {
			t.Fatalf("%s: %d %+v", bad, code, grids(admin))
		}
	}
	if g := grids(admin); !slices.Equal(g.Order, []string{"artist", "track", "album", "recent"}) || !g.Track.On || g.Track.Amount != 5 || g.More != "button" {
		t.Fatalf("the order of Home must stay as it was: %+v", g)
	}
	if code := set(admin, `{"order":["recent","artist","album","track"],"track":{"amount":20},"more":"link"}`); code != 200 {
		t.Fatalf("saving the order: %d", code)
	}
	for _, bad := range []string{`{"order":["recent"]}`, `{"order":["recent","recent","album","track"]}`, `{"order":["recent","artist","album","x"]}`, `{"track":{"amount":0}}`, `{"track":{"amount":201}}`, `{"more":"x"}`} {
		if code := set(admin, bad); code != 400 {
			t.Fatalf("%s: %d, want 400", bad, code)
		}
	}
	if g := grids(admin); !slices.Equal(g.Order, []string{"recent", "artist", "album", "track"}) || !g.Track.On || g.Track.Amount != 20 || g.More != "link" || g.Artist != want {
		t.Fatalf("order and tracks: %+v", g)
	}
	if g := grids(admin); g.Side == nil || len(g.Side) != 0 {
		t.Fatalf("a picture grid has the whole width until someone chooses otherwise: %v", g.Side)
	}
	if set(admin, `{"artist":{"on":false},"order":["artist","track","album","recent"]}`); !slices.Equal(grids(admin).Side, []string{"track"}) {
		t.Fatalf("two lists stand side by side: %v", grids(admin).Side)
	}
	if code := set(admin, `{"side":["track","recent"]}`); code != 200 || !slices.Equal(grids(admin).Side, []string{"track", "recent"}) {
		t.Fatalf("two by two: %d %v", code, grids(admin).Side)
	}
	for _, bad := range []string{`{"side":["artist"]}`, `{"side":["track","album"]}`, `{"side":["x"]}`, `{"side":["track","track"]}`} {
		if code := set(admin, bad); code != 400 {
			t.Fatalf("%s: %d, want 400", bad, code)
		}
	}
	if set(admin, `{"side":[]}`); grids(admin).Side == nil || len(grids(admin).Side) != 0 {
		t.Fatalf("all below each other must stay chosen: %v", grids(admin).Side)
	}
	if code := set(admin, `{"artist":{"period":"week","fallback":"month"},"track":{"period":"month","fallback":"all"}}`); code != 200 {
		t.Fatalf("saving the periods: %d", code)
	}
	for _, bad := range []string{`{"artist":{"fallback":"home"}}`, `{"album":{"fallback":"x"}}`, `{"track":{"period":"x"}}`, `{"track":{"period":""}}`, `{"track":{"fallback":"x"}}`} {
		if code := set(admin, bad); code != 400 {
			t.Fatalf("%s: %d, want 400", bad, code)
		}
	}
	if g := grids(admin); g.Artist.Period != "week" || g.Artist.Fallback != "month" || g.Album.Fallback != "" || g.Track.Period != "month" || g.Track.Fallback != "all" || g.Track.Amount != 20 {
		t.Fatalf("periods: %+v", g)
	}
	fresh := defaultGrids()
	fresh.Side = []string{"track"}
	if code, _, _ := call(h, "DELETE", "/api/v1/home-grids", "", "", ""); code != 401 {
		t.Fatalf("back to default without login: %d, want 401", code)
	}
	if code, _, _ := call(h, "DELETE", "/api/v1/home-grids", "", admin, ""); code != 200 || !reflect.DeepEqual(*grids(admin), fresh) {
		t.Fatalf("back to default: %d %+v", code, grids(admin))
	}
	if g := grids(""); g != nil {
		t.Fatalf("logged out, /me shows %+v", g)
	}
}

// Two settings changed at the same moment are both kept.
func TestHomeGridsAtTheSameTime(t *testing.T) {
	h := newHub(t, t.TempDir())
	defer h.Close()
	_, _, admin := call(h, "POST", "/api/v1/login", `{"password":"main-password"}`, "", "")
	for i := range 40 {
		period := []string{"week", "month"}[i%2]
		var wg sync.WaitGroup
		for _, kind := range []string{"artist", "album"} {
			wg.Go(func() {
				call(h, "POST", "/api/v1/home-grids", fmt.Sprintf(`{%q:{"period":%q}}`, kind, period), admin, "")
			})
		}
		wg.Wait()
		_, body, _ := call(h, "GET", "/api/v1/me", "", admin, "")
		var me struct{ Grids homeGrids }
		if err := json.Unmarshal([]byte(body), &me); err != nil || me.Grids.Artist.Period != period || me.Grids.Album.Period != period {
			t.Fatalf("round %d, want %s twice: %v %+v", i, period, err, me.Grids)
		}
	}
}

func TestTopOfTheLast90Days(t *testing.T) {
	e := newEnv(t)
	e.login()
	start := e.srv.startOfDay(time.Now())
	for name, days := range map[string]int{"Inside": -89, "Outside": -90} {
		if ok, _, err := e.st.AddListen(store.Listen{Artists: []string{name}, Album: name, Track: name, TS: start.AddDate(0, 0, days).Unix(), Client: "Player"}); !ok || err != nil {
			t.Fatalf("listen: %v", err)
		}
	}
	var list []store.Item
	r := e.do("GET", "/api/v1/top?kind=artist&period=quarter", nil, nil)
	if err := json.Unmarshal(r.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Title != "Inside" {
		t.Fatalf("%v %s", err, r.Body.String())
	}
}
