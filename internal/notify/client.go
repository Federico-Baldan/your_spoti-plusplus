// Package notify sends notifications through the owner's own Apprise API
// instance (https://github.com/caronc/apprise-api). The address and the
// service URLs come from the environment only and are secrets: they are never
// logged, stored or returned.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"strconv"
	"syscall"
	"time"
)

// Target is where messages go: a stored configuration (Key) of the Apprise
// API at URL, or addresses sent along with every message (URLs).
type Target struct {
	URL, Key, URLs, Tag string
}

// Configured reports whether notifications are set up.
func (t Target) Configured() bool { return t.URL != "" && (t.Key != "" || t.URLs != "") }

// Mode is "key" or "urls" ("" when not set up).
func (t Target) Mode() string {
	switch {
	case !t.Configured():
		return ""
	case t.Key != "":
		return "key"
	}
	return "urls"
}

// Message is one notification. Type is info, success, warning or failure.
type Message struct {
	Title, Body, Type string
	// Tag replaces the tag of the Target (stateful mode only).
	Tag string
}

// SendError says why a message was not delivered. It holds no part of the
// address or of Apprise's answer.
type SendError struct {
	Code   string // see Send
	Status int    // HTTP status, 0 = no answer
	// Retry: the message was certainly not delivered and a later try can work.
	Retry bool
	After time.Duration // wait demanded by the server
}

func (e *SendError) Error() string {
	if e.Status != 0 {
		return "apprise: " + e.Code + " (HTTP " + strconv.Itoa(e.Status) + ")"
	}
	return "apprise: " + e.Code
}

// Code is the reason of a delivery error ("" for nil).
func Code(err error) string {
	var e *SendError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Code
	}
	return "error"
}

var errBlocked = errors.New("address not allowed")

// Cloud metadata services outside the link-local ranges (AWS IPv6, Alibaba).
var metadata = []netip.Addr{netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("100.100.100.200")}

// allowed reports whether Apprise may be reached at the address. Loopback and
// private networks are normal for a self-hosted Apprise.
func allowed(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return false
	}
	for _, m := range metadata {
		if ip == m {
			return false
		}
	}
	return true
}

// Client posts messages to the Apprise API.
type Client struct {
	target Target
	http   *http.Client
}

// NewClient creates a client. Redirects and proxies are not used; the address
// is checked when connecting, after the name was resolved.
func NewClient(t Target) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !allowed(ap.Addr()) {
			return errBlocked
		}
		return nil
	}}
	return &Client{target: t, http: &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{Proxy: nil, DialContext: dialer.DialContext, ForceAttemptHTTP2: true,
			TLSHandshakeTimeout: 5 * time.Second, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Send delivers one message. Errors are *SendError with a Code: blocked,
// unreachable, timeout, redirect, auth, not_found, no_targets, partial,
// bad_request, busy, server_error or error.
func (c *Client) Send(ctx context.Context, m Message) error {
	body := map[string]string{"title": m.Title, "body": m.Body, "type": m.Type, "format": "text"}
	path := "notify/" // stateless: the addresses go along
	if c.target.Key != "" {
		path = "notify/" + url.PathEscape(c.target.Key)
		if tag := m.Tag; tag != "" {
			body["tag"] = tag
		} else if c.target.Tag != "" {
			body["tag"] = c.target.Tag
		}
	} else {
		body["urls"] = c.target.URLs
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return &SendError{Code: "error"}
	}
	base, err := url.Parse(c.target.URL)
	if err != nil {
		return &SendError{Code: "error"}
	}
	// Until there is a connection (TLS included), nothing has been sent.
	connected := false
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected = true },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath(path).String(), bytes.NewReader(payload))
	if err != nil {
		return &SendError{Code: "error"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		// err carries the whole address: only its kind is kept.
		return transportError(err, connected)
	}
	// The answer may quote service URLs: read a little, keep nothing.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	return statusError(resp)
}

func transportError(err error, connected bool) *SendError {
	var op *net.OpError
	var ne net.Error
	switch {
	case errors.Is(err, errBlocked):
		return &SendError{Code: "blocked"}
	case errors.As(err, &op) && op.Op == "dial":
		return &SendError{Code: "unreachable", Retry: true} // nothing was sent
	case errors.As(err, &ne) && ne.Timeout():
		return &SendError{Code: "timeout", Retry: !connected}
	}
	return &SendError{Code: "error"}
}

func statusError(resp *http.Response) error {
	e := &SendError{Status: resp.StatusCode}
	switch s := resp.StatusCode; {
	case s == http.StatusNoContent:
		e.Code = "no_targets"
	case s >= 200 && s < 300:
		return nil
	case s >= 300 && s < 400:
		e.Code = "redirect"
	case s == http.StatusBadRequest:
		e.Code = "bad_request"
	case s == http.StatusUnauthorized, s == http.StatusForbidden:
		e.Code = "auth"
	case s == http.StatusNotFound:
		e.Code = "not_found"
	case s == http.StatusFailedDependency:
		e.Code = "partial"
	case s == http.StatusTooManyRequests, s == http.StatusBadGateway, s == http.StatusServiceUnavailable:
		e.Code, e.Retry = "busy", true
		if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n > 0 {
			e.After = time.Duration(min(n, 3600)) * time.Second
		}
	default:
		e.Code = "server_error"
	}
	return e
}
