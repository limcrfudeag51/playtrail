package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStaticFilesAnswer304WhenUnchanged(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/", nil, nil)
	tag := r.Header().Get("ETag")
	if r.Code != 200 || tag == "" {
		t.Fatalf("first load of index.html: %d, ETag %q", r.Code, tag)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("If-None-Match", tag)
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotModified {
		t.Fatalf("second load with the same ETag: %d, want 304", rr.Code)
	}
}
