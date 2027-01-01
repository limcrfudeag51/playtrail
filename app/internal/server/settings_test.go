package server

import (
	"encoding/json"
	"testing"
)

// All settings in one answer: the same as each part gives on its own, and nothing without logging in.
func TestSettingsInOneAnswer(t *testing.T) {
	e := newEnv(t)
	if r := e.do("GET", "/api/v1/settings", nil, nil); r.Code != 401 {
		t.Fatalf("without login: %d", r.Code)
	}
	e.login()
	var all map[string]struct {
		Status int
		Data   json.RawMessage
	}
	if err := json.Unmarshal(e.do("GET", "/api/v1/settings", nil, nil).Body.Bytes(), &all); err != nil || len(all) != len(settingsParts) {
		t.Fatalf("%d parts: %v", len(all), err)
	}
	for name, p := range all {
		r := e.do("GET", "/api/v1/"+name, nil, nil)
		var a, b any
		if json.Unmarshal(r.Body.Bytes(), &a) != nil || json.Unmarshal(p.Data, &b) != nil {
			t.Fatalf("%s is no JSON", name)
		}
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if p.Status != r.Code || (name == "me" && p.Status != 200) || string(x) != string(y) {
			t.Errorf("%s: %d %s, alone %d %s", name, p.Status, y, r.Code, x)
		}
	}
}
