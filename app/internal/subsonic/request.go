// Package subsonic builds requests shared by player detection and artwork.
package subsonic

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// NewRequest keeps legacy Subsonic GET requests compatible. API keys travel
// in the form body only. The local owner used for filtering is never sent as u.
func NewRequest(ctx context.Context, endpoint, params string) (*http.Request, error) {
	q, err := url.ParseQuery(params)
	if err != nil {
		return nil, errors.New("invalid Subsonic parameters")
	}
	if !q.Has("apiKey") {
		return http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params, nil)
	}
	if q.Get("apiKey") == "" {
		return nil, errors.New("empty Navidrome API key")
	}
	for _, k := range []string{"u", "p", "t", "s"} {
		q.Del(k)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(q.Encode()))
	if err == nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req, err
}
