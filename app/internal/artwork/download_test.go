package artwork

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"

	"playtrail/internal/egress"
)

type imageFixture []byte

func (pic imageFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(pic)), Request: r}, nil
}

func TestImageDialer(t *testing.T) {
	for _, tc := range []struct {
		name      string
		addresses []string
		want      int
	}{
		{"empty", nil, 0},
		{"mixed", []string{"8.8.8.8", "192.168.1.1"}, 0},
		{"private", []string{"::1"}, 0},
		{"dual stack", []string{"2606:4700:4700::1111", "8.8.8.8"}, 2},
		{"public", []string{"8.8.8.8"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookups, calls := 0, 0
			d := imageDialer{
				lookup: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
					lookups++
					if host != "covers.example" {
						t.Fatal("unexpected lookup")
					}
					var ips []netip.Addr
					for _, s := range tc.addresses {
						ips = append(ips, netip.MustParseAddr(s))
					}
					return ips, nil
				},
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					calls++
					if calls > tc.want || address != net.JoinHostPort(tc.addresses[calls-1], "443") {
						t.Fatalf("unexpected destination %q", address)
					}
					if calls < tc.want {
						return nil, errors.New("first address unavailable")
					}
					a, b := net.Pipe()
					b.Close()
					return a, nil
				}}
			c, err := d.dialContext(t.Context(), "tcp", "covers.example:443")
			if c != nil {
				c.Close()
			}
			if (err == nil) != (tc.want > 0) || calls != tc.want || lookups != 1 {
				t.Fatalf("calls=%d lookups=%d err=%v", calls, lookups, err)
			}
		})
	}
}

type imageRoundTrip func(*http.Request) (*http.Response, error)

func (fn imageRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestCoverRedirects(t *testing.T) {
	pic := testJPEG(t)
	for _, tc := range []struct {
		location string
		ok       bool
	}{
		{"https://archive.example/cover.jpg?size=500", true},
		{"/images/front.jpg", true},
		{"http://localhost./art", false},
		{"http://192.168.1.1/art", false},
	} {
		calls := 0
		f := Fetcher{Gate: egress.Open{}, ImageTransport: imageRoundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {tc.location}}, Body: http.NoBody, Request: req}, nil
			}
			return imageFixture(pic).RoundTrip(req)
		})}
		data, err := f.download(egress.To(f.gated(t.Context()), "caa"), "https://coverartarchive.org/release/fixture/front")
		if tc.ok && (err != nil || calls != 2 || !bytes.Equal(pic, data)) {
			t.Errorf("valid redirect failed: %v", err)
		}
		if !tc.ok && (err == nil || calls != 1) {
			t.Error("invalid redirect should be rejected before the second request")
		}
	}
}
