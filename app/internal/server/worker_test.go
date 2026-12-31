package server

import (
	"strings"
	"testing"
	"testing/fstest"
)

// The browser keeps the website files until sw.js changes: any changed file must change it.
func TestWorkerNameFollowsTheFiles(t *testing.T) {
	web := func(app string) fstest.MapFS {
		return fstest.MapFS{"app.js": {Data: []byte(app)}, "sw.js": {Data: []byte("const SHELL = 'playtrail-shell-v1';")}}
	}
	a, same, b := string(versionedWorker(web("one"))), string(versionedWorker(web("one"))), string(versionedWorker(web("two")))
	if a != same || a == b || !strings.HasSuffix(a, "-v1';") {
		t.Fatalf("one: %s, again: %s, two: %s", a, same, b)
	}
	r := newEnv(t).do("GET", "/sw.js", nil, nil)
	if r.Code != 200 || !strings.Contains(r.Header().Get("Content-Type"), "javascript") || strings.Contains(r.Body.String(), "'playtrail-shell-v") {
		t.Fatalf("sw.js: %d %s", r.Code, r.Header().Get("Content-Type"))
	}
}
