package artwork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"playtrail/internal/egress"
)

// This file decides how a service is asked: how fast, when again after an error, and when it is left alone for a while.
// An answer is one of three: found (nil), not there (errNone), or ask again later (*later or any other error).

// errNone: the service answered that it does not have it, and asking again soon will not change that.
var errNone = errors.New("status 404")

// later: the service is left alone until a given time because it is too busy or keeps failing.
type later struct {
	until time.Time
	cause error // why, when this was decided just now; nil while a pause is already running
}

func (l *later) Error() string {
	return fmt.Sprintf("paused until %s (%v)", l.until.Format(time.RFC3339), l.cause)
}

const (
	asks     = 5               // how often a busy service is asked before it gets a pause
	maxFails = 3               // errors in a row that give a pause
	minPause = time.Minute     // MusicBrainz says "in 1 second" all day long when it is busy
	busy     = 5 * time.Minute // the pause when the service does not say how long
	maxBusy  = 7 * 24 * time.Hour
	patience = 10 * time.Second // a shorter wait than this is sat out; also the longest a service may take to answer
)

// again is the wait before a busy service is asked once more; it doubles each time.
var again = time.Second

// lane is the queue in front of one service, shared by all users of the server.
type lane struct {
	mu          sync.Mutex
	next, until time.Time // when the next question may go out; until when the service is left alone
	fails       int       // errors in a row
}

func (l *lane) paused() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Now().Before(l.until) {
		return &later{until: l.until}
	}
	return nil
}

// wait blocks until the next question may go out and books the slot after it.
func (l *lane) wait(ctx context.Context, gap time.Duration) error {
	if err := l.paused(); err != nil {
		return err
	}
	l.mu.Lock()
	d := max(time.Until(l.next), 0)
	l.next = time.Now().Add(d + gap)
	l.mu.Unlock()
	if !sleepCtx(ctx, d) {
		return ctx.Err()
	}
	return l.paused() // another question may have hit the limit while this one waited
}

// hold keeps the next question back for at least d.
func (l *lane) hold(d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := time.Now().Add(d); t.After(l.next) {
		l.next = t
	}
}

func (l *lane) pause(d time.Duration, cause error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := time.Now().Add(d); t.After(l.until) {
		l.until = t
	}
	return &later{until: l.until, cause: cause}
}

// result counts the errors in a row: a service that keeps failing gets a pause, so it does not hold up the others.
func (l *lane) result(err error) error {
	l.mu.Lock()
	if l.fails++; err == nil || err == errNone {
		l.fails = 0
	}
	n := l.fails
	l.mu.Unlock()
	if n >= maxFails {
		return l.pause(busy, err)
	}
	return err
}

// retryAfter reads a Retry-After header: a number of seconds or a date.
func retryAfter(h string, now time.Time) time.Duration {
	h = strings.TrimSpace(h)
	d := busy
	if n, err := strconv.ParseInt(h, 10, 64); err == nil && n > 0 {
		d = time.Duration(min(n, int64(maxBusy/time.Second))) * time.Second
	} else if at, err := http.ParseTime(h); err == nil && at.After(now) {
		d = at.Sub(now)
	}
	return min(d, maxBusy)
}

// ask sends req and reads the JSON answer into v; with v nil it only checks whether the address leads somewhere.
func (l *lane) ask(ctx context.Context, hc *http.Client, gap time.Duration, req *http.Request, v any) error {
	for n := 1; ; n++ {
		if err := l.wait(ctx, gap); err != nil {
			return err
		}
		status, retry, err := send(ctx, hc, req, v)
		switch {
		case ctx.Err() != nil: // stopped, which says nothing about the service
			return ctx.Err()
		case errors.Is(err, egress.ErrOff): // switched off by this account just now: the others can still use it
			return err
		case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable || status == http.StatusForbidden:
			d := retryAfter(retry, time.Now())
			if n == asks || (retry != "" && d > patience) {
				return l.pause(max(d, minPause), err)
			}
			if retry == "" {
				d = 0
			}
			l.hold(max(d, again<<(n-1)))
		default:
			return l.result(err)
		}
	}
}

func send(ctx context.Context, hc *http.Client, req *http.Request, v any) (status int, retry string, err error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	req = req.Clone(ctx)
	if req.GetBody != nil { // asked more than once
		if req.Body, err = req.GetBody(); err != nil {
			return 0, "", err
		}
	}
	req.Header.Set("User-Agent", "Playtrail/1.0 (self-hosted scrobbler)")
	c := *hc
	if v == nil {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	resp, err := c.Do(req)
	if err != nil {
		if u, ok := err.(*url.Error); ok && req.URL.Query().Has("api_key") { // the key stays out of the log
			u.URL, _, _ = strings.Cut(u.URL, "?")
		}
		return 0, "", err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return resp.StatusCode, "", errNone
	case v == nil && resp.StatusCode < 400:
		return resp.StatusCode, "", nil
	case resp.StatusCode != http.StatusOK:
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, resp.Header.Get("Retry-After"), fmt.Errorf("%s: status %d", req.URL.Host, resp.StatusCode)
	}
	return resp.StatusCode, "", json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// get asks for a JSON document.
func (l *lane) get(ctx context.Context, hc *http.Client, gap time.Duration, u string, v any) error {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	return l.ask(ctx, hc, gap, req, v)
}
