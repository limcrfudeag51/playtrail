// Package server holds the HTTP layer: web API, ListenBrainz-compatible API, auth and static files.
package server

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is read from PLAYTRAIL_* environment variables (a *_FILE variant is supported for secrets).
type Config struct {
	Port                        string
	DataDir                     string
	Password                    string
	Username                    string
	TZ                          *time.Location
	LoginGate                   bool
	RelayURL                    string
	RelayToken                  string
	SubsonicURL, SubsonicParams string                    // optional: Navidrome, to learn which app plays (Arpeggi, Sonora)
	JellyfinURL, JellyfinKey    string                    // optional: Jellyfin, for album covers
	ImageSrc                    map[string]bool           // enabled image sources
	SpotifyID, SpotifySecret    string                    // optional: Spotify as picture source
	LastfmKey                   string                    // optional: a Last.fm API key (Pro) for everyone on this server
	OIDC                        OIDCConfig                // optional: log in through the owner's own login service
	Secure                      bool                      // set the Secure flag on cookies (behind https)
	TrustedProxies              []*net.IPNet              // CIDRs whose X-Forwarded-For / X-Forwarded-Proto headers are trusted
	AllowPrivateAddresses       bool                      // allow RFC1918 LAN addresses for Navidrome and Jellyfin
	AllowLocalAddresses         bool                      // allow loopback addresses for Navidrome and Jellyfin (dev/testing)
	DisableUpdates              bool                      // disable outbound GitHub update checks
	Offline                     bool                      // contact no other service at all, whatever Settings → Privacy says
	ResetTwoFactor              bool                      // switch two-step login of the main user off at every start
	LogTitles                   bool                      // names of tracks, albums and artists in the server log
	Barred                      func(service string) bool // for added users: what the main user switched off for everyone
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	if f := os.Getenv(k + "_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return def
}

func envBool(k string, def bool) bool {
	b, err := strconv.ParseBool(env(k, ""))
	if err != nil {
		return def
	}
	return b
}

func parseCIDRs(raw string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				return nil, errors.New("invalid IP/CIDR in PLAYTRAIL_TRUSTED_PROXIES: " + part)
			}
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			part = part + "/" + strconv.Itoa(bits)
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			return nil, errors.New("invalid IP/CIDR in PLAYTRAIL_TRUSTED_PROXIES: " + part)
		}
		out = append(out, n)
	}
	return out, nil
}

func isWeakPassword(pw string) bool {
	if len(pw) < 8 {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(pw)) {
	case "change-this-password", "changeme", "password", "wachtwoord", "12345678", "123456789", "admin123", "qwerty123":
		return true
	}
	return false
}

func validateHTTPURL(raw, name string) error {
	p, err := url.Parse(raw)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Hostname() == "" {
		return errors.New(name + " must be a valid http(s):// URL")
	}
	return nil
}

// LoadConfig reads and validates the environment.
func LoadConfig() (Config, error) {
	proxies, err := parseCIDRs(env("PLAYTRAIL_TRUSTED_PROXIES", "127.0.0.1/32,::1/128"))
	if err != nil {
		return Config{}, err
	}
	c := Config{
		Port: env("PLAYTRAIL_PORT", "4110"), DataDir: env("PLAYTRAIL_DATA_DIR", "/data"),
		Password: env("PLAYTRAIL_PASSWORD", ""), Username: env("PLAYTRAIL_USERNAME", ""),
		LoginGate: envBool("PLAYTRAIL_LOGIN_GATE", true), Secure: envBool("PLAYTRAIL_SECURE_COOKIES", false),
		RelayURL: strings.TrimRight(env("PLAYTRAIL_LBZ_RELAY_URL", ""), "/"), RelayToken: env("PLAYTRAIL_LBZ_RELAY_TOKEN", ""),
		SubsonicURL: strings.TrimRight(env("PLAYTRAIL_SUBSONIC_URL", ""), "/"), SubsonicParams: env("PLAYTRAIL_SUBSONIC_PARAMS", ""),
		JellyfinURL: strings.TrimRight(env("PLAYTRAIL_JELLYFIN_URL", ""), "/"), JellyfinKey: env("PLAYTRAIL_JELLYFIN_API_KEY", ""),
		SpotifyID: env("PLAYTRAIL_SPOTIFY_CLIENT_ID", ""), SpotifySecret: env("PLAYTRAIL_SPOTIFY_CLIENT_SECRET", ""),
		LastfmKey: strings.TrimSpace(env("PLAYTRAIL_LASTFM_API_KEY", "")),
		OIDC: OIDCConfig{Issuer: strings.TrimSpace(env("PLAYTRAIL_OIDC_ISSUER", "")), // as it is: a slash at the end counts
			ClientID: strings.TrimSpace(env("PLAYTRAIL_OIDC_CLIENT_ID", "")), ClientSecret: strings.TrimSpace(env("PLAYTRAIL_OIDC_CLIENT_SECRET", "")),
			Name: cut(strings.TrimSpace(env("PLAYTRAIL_OIDC_NAME", "SSO")), 40)},
		TrustedProxies:        proxies,
		AllowPrivateAddresses: envBool("PLAYTRAIL_ALLOW_PRIVATE_ADDRESSES", envBool("PLAYTRAIL_ALLOW_PRIVATE_NAVIDROME", true)), // the old names still work,
		AllowLocalAddresses:   envBool("PLAYTRAIL_ALLOW_LOCAL_ADDRESSES", envBool("PLAYTRAIL_ALLOW_LOCAL_NAVIDROME", false)),
		DisableUpdates:        envBool("PLAYTRAIL_DISABLE_UPDATES", false),
		Offline:               envBool("PLAYTRAIL_OFFLINE", false),
		ResetTwoFactor:        envBool("PLAYTRAIL_RESET_2FA", false),
		LogTitles:             envBool("PLAYTRAIL_LOG_TITLES", false),
		ImageSrc: map[string]bool{
			"caa":         !envBool("PLAYTRAIL_DISABLE_COVER_ART_ARCHIVE", false),
			"deezer":      !envBool("PLAYTRAIL_DISABLE_DEEZER", false),
			"itunes":      !envBool("PLAYTRAIL_DISABLE_ITUNES", false),
			"musicbrainz": !envBool("PLAYTRAIL_DISABLE_MUSICBRAINZ", false),
		},
	}
	if p, err := strconv.Atoi(c.Port); err != nil || p < 1 || p > 65535 {
		return c, errors.New("PLAYTRAIL_PORT must be a valid port number (1-65535)")
	}
	if isWeakPassword(c.Password) {
		return c, errors.New("PLAYTRAIL_PASSWORD is missing, shorter than 8 characters or a common default password")
	}
	if (c.RelayURL == "") != (c.RelayToken == "") {
		return c, errors.New("PLAYTRAIL_LBZ_RELAY_URL and PLAYTRAIL_LBZ_RELAY_TOKEN must be set together")
	}
	if c.RelayURL != "" {
		if err := validateHTTPURL(c.RelayURL, "PLAYTRAIL_LBZ_RELAY_URL"); err != nil {
			return c, err
		}
	}
	if (c.SubsonicURL == "") != (c.SubsonicParams == "") {
		return c, errors.New("PLAYTRAIL_SUBSONIC_URL and PLAYTRAIL_SUBSONIC_PARAMS must be set together")
	}
	if c.SubsonicURL != "" {
		if err := validateHTTPURL(c.SubsonicURL, "PLAYTRAIL_SUBSONIC_URL"); err != nil {
			return c, err
		}
	}
	if (c.JellyfinURL == "") != (c.JellyfinKey == "") {
		return c, errors.New("PLAYTRAIL_JELLYFIN_URL and PLAYTRAIL_JELLYFIN_API_KEY must be set together")
	}
	if c.JellyfinURL != "" {
		if err := validateHTTPURL(c.JellyfinURL, "PLAYTRAIL_JELLYFIN_URL"); err != nil {
			return c, err
		}
	}
	if (c.OIDC.Issuer == "") != (c.OIDC.ClientID == "") {
		return c, errors.New("PLAYTRAIL_OIDC_ISSUER and PLAYTRAIL_OIDC_CLIENT_ID must be set together")
	}
	if c.OIDC.Issuer != "" {
		if err := validateHTTPURL(c.OIDC.Issuer, "PLAYTRAIL_OIDC_ISSUER"); err != nil {
			return c, err
		}
	}
	tz := env("PLAYTRAIL_TZ", "UTC")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return c, errors.New("PLAYTRAIL_TZ is not a valid time zone: " + tz)
	}
	c.TZ = loc
	return c, nil
}
