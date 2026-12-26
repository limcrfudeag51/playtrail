package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A web page instead of the API's answer is not a delivery: the listen stays queued. A real refusal does not.
func TestRelayKeepsListenDuringBotCheck(t *testing.T) {
	const page = "\n<!DOCTYPE html><title>Verifying your browser</title>"
	for _, c := range []struct {
		status int
		answer string
		left   int
	}{
		{200, page, 1}, {403, page, 1},
		{200, `{"status":"ok"}`, 0}, {200, "", 0}, {403, `{"error":"no"}`, 0}, {400, `{"error":"bad listen"}`, 0},
	} {
		s := newEnv(t).srv
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.answer)
		}))
		s.Cfg.RelayURL, s.Cfg.RelayToken = srv.URL, "x"
		left := func() (n int) {
			s.St.DB.QueryRow(`SELECT count(*) FROM relay_queue`).Scan(&n)
			return n
		}
		s.enqueueRelay([]byte(`{}`), false)
		if s.relayOnce(); left() != c.left {
			t.Errorf("status %d with %q: %d left in the queue, want %d", c.status, c.answer, left(), c.left)
		}
		if c.left == 1 { // the bot check is over: the same listen is still delivered
			c.status, c.answer = 200, `{"status":"ok"}`
			s.St.DB.Exec(`UPDATE relay_queue SET next_try=0`)
			if s.relayOnce(); left() != 0 {
				t.Error("a delivered listen stayed queued")
			}
		}
		srv.Close()
	}
}
