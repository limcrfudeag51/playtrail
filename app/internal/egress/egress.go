// Package egress is Playtrail's one door to the internet. Every request to someone else's server goes through a
// Transport, which asks the Gate of the account it is for whether that service may be contacted. A request that does
// not say which service or account it is for is refused, so code that forgets to ask never lets anything out.
//
// Only the owner's own servers have a client of their own: Navidrome and Jellyfin (server/navidrome.go) and the login
// service of single sign-on (server/oidc.go).
package egress

import (
	"context"
	"errors"
	"net/http"
)

// Gate holds what one account allows.
type Gate interface {
	May(service string) bool // whether this service may be contacted now
	Note(service string)     // a request to it goes out right now
}

// ErrOff is the answer to a request for a service that is switched off.
var ErrOff = errors.New("switched off in Settings → Privacy")

type (
	gateKey    struct{}
	serviceKey struct{}
)

// With makes requests with ctx ask gate g.
func With(ctx context.Context, g Gate) context.Context { return context.WithValue(ctx, gateKey{}, g) }

// To says which service requests with ctx are for. A redirect keeps it: covers often live on another host.
func To(ctx context.Context, service string) context.Context {
	return context.WithValue(ctx, serviceKey{}, service)
}

// Off reports whether the gate in ctx has the service switched off, to skip the work instead of being refused.
// Without a gate it says no; Transport then refuses the request itself.
func Off(ctx context.Context, service string) bool {
	g, ok := ctx.Value(gateKey{}).(Gate)
	return ok && !g.May(service)
}

// Transport lets a request through only when the gate allows its service.
type Transport struct {
	Gate Gate              // for a client that belongs to one account; nil uses the gate in the request's context
	Next http.RoundTripper // nil is http.DefaultTransport
}

func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	g := t.Gate
	if g == nil {
		g, _ = r.Context().Value(gateKey{}).(Gate)
	}
	service, _ := r.Context().Value(serviceKey{}).(string)
	if g == nil || service == "" || !g.May(service) {
		if r.Body != nil {
			r.Body.Close()
		}
		return nil, ErrOff
	}
	g.Note(service)
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(r)
}

// Open is a gate that allows everything, for tests.
type Open struct{}

func (Open) May(string) bool { return true }
func (Open) Note(string)     {}
