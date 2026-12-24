// Package config reads the configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
)

// Config holds all settings of the app. Secrets come from the .env file of
// the container, normal values from the container settings.
type Config struct {
	HTTPAddr    string // HTTP_ADDR, default :8080
	BaseURL     string // BASE_URL, public URL without trailing slash, e.g. https://music.example.com
	DatabaseURL string // DATABASE_URL

	// ReportsURL is a separate origin for the content of listening reports
	// (REPORTS_URL, e.g. https://music-reports.example.com). There the pages
	// may keep their own origin (sandbox with allow-same-origin), so embedded
	// players like Spotify work. Empty: content under BASE_URL with an
	// opaque origin.
	ReportsURL string

	SpotifyClientID     string // SPOTIFY_CLIENT_ID
	SpotifyClientSecret string // SPOTIFY_CLIENT_SECRET

	// SessionKey is behind the stored hashes, the signatures and the encryption
	// keys of the app, so a database dump alone does not allow to forge
	// sessions or to use anybody's Spotify account.
	SessionKey string // SESSION_KEY (min. 32 characters)

	MetricsToken string // METRICS_TOKEN, empty = /metrics disabled (404)

	// TZ, default Europe/Rome: the statistics zone of accounts without their
	// own, and the zone of the log times.
	DefaultTimezone string
	Location        *time.Location // DefaultTimezone, loaded

	MongoURI string // MONGO_URI, only for "app import-mongo"

	PollInterval     time.Duration // POLL_INTERVAL, recently-played, default 120s
	SkipPollInterval time.Duration // SKIP_POLL_INTERVAL, currently-playing, default 10s
	SkipTracker      bool          // SKIP_TRACKER, default true

	// RegistrationOff refuses new MCP clients (MCP_REGISTRATION=false); the
	// ones already registered keep working.
	RegistrationOff bool

	// NewReleases looks up new releases of followed artists (NEW_RELEASES,
	// default true). Accounts can also switch it off for themselves.
	NewReleases bool

	// GenreLookup asks MusicBrainz for the genres of artists Spotify gives
	// none for (GENRE_LOOKUP=musicbrainz, default off).
	GenreLookup bool

	// Apprise is where notifications go (APPRISE_API_URL with
	// APPRISE_CONFIG_KEY or APPRISE_URLS, optional APPRISE_TAG). Secrets.
	Apprise notify.Target

	PlaylistBackupInterval time.Duration // PLAYLIST_BACKUP_INTERVAL, default 6h

	ImportDir string // IMPORT_DIR, uploaded Spotify data exports, default /tmp/imports

	SecureCookies bool // derived: BaseURL starts with https
}

// Load reads the environment. Missing required values are reported together.
func Load() (*Config, error) {
	c := &Config{
		HTTPAddr:            env("HTTP_ADDR", ":8080"),
		BaseURL:             strings.TrimRight(env("BASE_URL", "http://127.0.0.1:8080"), "/"),
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		SpotifyClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		SpotifyClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		SessionKey:          os.Getenv("SESSION_KEY"),
		MetricsToken:        os.Getenv("METRICS_TOKEN"),
		DefaultTimezone:     env("TZ", "Europe/Rome"),
		MongoURI:            os.Getenv("MONGO_URI"),
		ImportDir:           env("IMPORT_DIR", "/tmp/imports"),
	}
	c.ReportsURL = strings.TrimRight(os.Getenv("REPORTS_URL"), "/")
	c.BaseURL, c.ReportsURL = lowerScheme(c.BaseURL), lowerScheme(c.ReportsURL)
	var errs []error
	var err error
	if c.PollInterval, err = duration("POLL_INTERVAL", 120*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.SkipPollInterval, err = duration("SKIP_POLL_INTERVAL", 10*time.Second); err != nil {
		errs = append(errs, err)
	}
	if c.SkipTracker, err = boolean("SKIP_TRACKER", true); err != nil {
		errs = append(errs, err)
	}
	if c.NewReleases, err = boolean("NEW_RELEASES", true); err != nil {
		errs = append(errs, err)
	}
	registration, err := boolean("MCP_REGISTRATION", true)
	if err != nil {
		errs = append(errs, err)
	}
	c.RegistrationOff = err == nil && !registration
	switch v := os.Getenv("GENRE_LOOKUP"); v {
	case "", "off":
	case "musicbrainz":
		c.GenreLookup = true
	default:
		errs = append(errs, fmt.Errorf("GENRE_LOOKUP: musicbrainz or off expected, got %q", v))
	}
	c.Apprise = notify.Target{URL: os.Getenv("APPRISE_API_URL"), Key: os.Getenv("APPRISE_CONFIG_KEY"),
		URLs: os.Getenv("APPRISE_URLS"), Tag: os.Getenv("APPRISE_TAG")}
	if err := checkApprise(c.Apprise); err != nil {
		errs = append(errs, err)
	}
	if c.PlaylistBackupInterval, err = duration("PLAYLIST_BACKUP_INTERVAL", 6*time.Hour); err != nil {
		errs = append(errs, err)
	}
	if c.Location, err = time.LoadLocation(c.DefaultTimezone); err != nil {
		errs = append(errs, fmt.Errorf("TZ: %w", err))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || u.Scheme == "" || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL: absolute URL expected, got %q", c.BaseURL))
	}
	if c.ReportsURL != "" {
		w, err := url.Parse(c.ReportsURL)
		b, _ := url.Parse(c.BaseURL)
		switch {
		case err != nil || w.Scheme == "" || w.Host == "" || (w.Path != "" && w.Path != "/"):
			errs = append(errs, fmt.Errorf("REPORTS_URL: absolute URL without path expected, got %q", c.ReportsURL))
		case b != nil && strings.EqualFold(w.Hostname(), b.Hostname()):
			// Not only another port: cookies are shared between ports.
			errs = append(errs, errors.New("REPORTS_URL must use another host name than BASE_URL (another port is not enough)"))
		}
	}
	c.SecureCookies = strings.HasPrefix(c.BaseURL, "https://")
	return c, errors.Join(errs...)
}

// lowerScheme writes the scheme of a URL in lower case (it is
// case-insensitive), so that "HTTPS://" counts as HTTPS everywhere: secure
// cookies, the redirect URI and the addresses given to clients.
func lowerScheme(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return raw
	}
	return u.Scheme + raw[len(u.Scheme):]
}

// ValidateServe checks the values that "app serve" needs.
func (c *Config) ValidateServe() error {
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is missing"))
	}
	if c.SpotifyClientID == "" || c.SpotifyClientSecret == "" {
		errs = append(errs, errors.New("SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET are required"))
	}
	if len(c.SessionKey) < 32 {
		errs = append(errs, errors.New("SESSION_KEY must have at least 32 characters"))
	}
	return errors.Join(errs...)
}

// PlainHTTPExposed reports whether BASE_URL is plain HTTP on an address other
// than this machine's: session cookies and data travel unencrypted.
func (c *Config) PlainHTTPExposed() bool {
	u, err := url.Parse(c.BaseURL) // lower-cases the scheme
	if err != nil || u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback())
}

// ReportsHost is the host (with port) of REPORTS_URL, "" when not set.
func (c *Config) ReportsHost() string {
	if c.ReportsURL == "" {
		return ""
	}
	u, err := url.Parse(c.ReportsURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Host)
}

// ReportsOwnOrigin reports whether listening reports may keep their own origin
// (sandbox with allow-same-origin) on REPORTS_URL. Not over plain HTTP when
// that host is related to the app's host: a script there could then set the
// app's session cookie. With HTTPS the __Host- cookies cannot be set from there.
func (c *Config) ReportsOwnOrigin() bool {
	if c.ReportsURL == "" {
		return false
	}
	if c.SecureCookies || strings.HasPrefix(c.BaseURL, "https://") {
		return true
	}
	app, err := url.Parse(c.BaseURL)
	if err != nil {
		return false
	}
	reports, err := url.Parse(c.ReportsURL)
	if err != nil {
		return false
	}
	return !relatedHosts(app.Hostname(), reports.Hostname())
}

// relatedHosts reports whether a page on one host can set cookies that the
// browser also sends to the other: both under one registrable domain.
func relatedHosts(a, b string) bool {
	if net.ParseIP(a) != nil || net.ParseIP(b) != nil {
		return strings.EqualFold(a, b)
	}
	da, errA := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(a))
	db, errB := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(b))
	if errA != nil || errB != nil {
		// A bare name ("nas", "localhost") takes no domain cookies.
		return strings.EqualFold(a, b)
	}
	return da == db
}

// CookieName is the name a cookie of the app is sent under. With HTTPS the
// __Host- prefix makes the browser refuse the same name set by another host of
// the domain, with a Domain or with another Path.
func (c *Config) CookieName(name string) string {
	if c.SecureCookies {
		return "__Host-" + name
	}
	return name
}

// SpotifyRedirectURI is the callback registered in the Spotify dashboard.
func (c *Config) SpotifyRedirectURI() string {
	return c.BaseURL + "/api/oauth/spotify/callback"
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func duration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s: positive duration expected (e.g. 120s), got %q", key, v)
	}
	return d, nil
}

func boolean(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: true or false expected, got %q", key, v)
	}
	return b, nil
}

var appriseKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// checkApprise validates the notification settings. The values are secrets:
// no message contains them.
func checkApprise(t notify.Target) error {
	if t.URL == "" {
		if t.Key != "" || t.URLs != "" {
			return errors.New("APPRISE_API_URL: needed with APPRISE_CONFIG_KEY or APPRISE_URLS")
		}
		return nil
	}
	u, err := url.Parse(t.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("APPRISE_API_URL: an http or https address expected")
	}
	if (t.Key == "") == (t.URLs == "") {
		return errors.New("APPRISE_API_URL: set exactly one of APPRISE_CONFIG_KEY and APPRISE_URLS")
	}
	if t.Key != "" && !appriseKey.MatchString(t.Key) {
		return errors.New("APPRISE_CONFIG_KEY: letters, digits, - and _ only (at most 128)")
	}
	return nil
}
