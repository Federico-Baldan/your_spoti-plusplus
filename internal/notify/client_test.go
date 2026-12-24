package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

type request struct {
	method, path, auth string
	body               map[string]any
}

// apprise is a fake Apprise API that answers every request with status.
func apprise(t *testing.T, status int, header http.Header) (*httptest.Server, *[]request) {
	t.Helper()
	got := &[]request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		auth, password, _ := r.BasicAuth()
		*got = append(*got, request{r.Method, r.URL.Path, auth + ":" + password, body})
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		fmt.Fprint(w, "SECRET-ANSWER tgram://SECRET-TOKEN/1")
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func send(t *testing.T, target Target, m Message) error {
	t.Helper()
	return NewClient(target).Send(context.Background(), m)
}

var msg = Message{Title: "Title", Body: "Body", Type: "warning"}

func TestSendStateful(t *testing.T) {
	srv, got := apprise(t, 200, nil)
	// a path prefix and Basic Auth in the address are kept
	base := strings.Replace(srv.URL, "://", "://me:pass@", 1) + "/apprise/"
	if err := send(t, Target{URL: base, Key: "my-key", Tag: "all"}, msg); err != nil {
		t.Fatal(err)
	}
	m := msg
	m.Tag = "alerts"
	if err := send(t, Target{URL: base, Key: "my-key", Tag: "all"}, m); err != nil {
		t.Fatal(err)
	}
	if err := send(t, Target{URL: base, Key: "my-key"}, msg); err != nil {
		t.Fatal(err)
	}
	r := (*got)[0]
	if r.method != "POST" || r.path != "/apprise/notify/my-key" || r.auth != "me:pass" {
		t.Errorf("request: %+v", r)
	}
	want := map[string]any{"title": "Title", "body": "Body", "type": "warning", "format": "text", "tag": "all"}
	if fmt.Sprint(r.body) != fmt.Sprint(want) {
		t.Errorf("body: %v", r.body)
	}
	if (*got)[1].body["tag"] != "alerts" {
		t.Errorf("category tag: %v", (*got)[1].body)
	}
	if _, ok := (*got)[2].body["tag"]; ok {
		t.Errorf("no tag: %v", (*got)[2].body)
	}
}

func TestSendStateless(t *testing.T) {
	srv, got := apprise(t, 200, nil)
	m := msg
	m.Tag = "alerts" // addresses given per request have no tags
	if err := send(t, Target{URL: srv.URL, URLs: "json://one json://two", Tag: "all"}, m); err != nil {
		t.Fatal(err)
	}
	r := (*got)[0]
	want := map[string]any{"title": "Title", "body": "Body", "type": "warning", "format": "text", "urls": "json://one json://two"}
	if r.path != "/notify/" || fmt.Sprint(r.body) != fmt.Sprint(want) {
		t.Errorf("request: %+v", r)
	}
}

func TestSendErrors(t *testing.T) {
	const secretKey = "secret-key"
	for _, c := range []struct {
		status int
		header http.Header
		code   string
		retry  bool
		after  time.Duration
	}{
		{204, nil, "no_targets", false, 0},
		{400, nil, "bad_request", false, 0},
		{401, nil, "auth", false, 0},
		{403, nil, "auth", false, 0},
		{404, nil, "not_found", false, 0},
		{424, nil, "partial", false, 0},
		{429, http.Header{"Retry-After": {"120"}}, "busy", true, 2 * time.Minute},
		{429, http.Header{"Retry-After": {"999999999"}}, "busy", true, time.Hour},
		{500, nil, "server_error", false, 0},
		{502, nil, "busy", true, 0},
		{503, nil, "busy", true, 0},
		{504, nil, "server_error", false, 0},
	} {
		srv, _ := apprise(t, c.status, c.header)
		err := send(t, Target{URL: strings.Replace(srv.URL, "://", "://me:pass@", 1), Key: secretKey}, msg)
		e, ok := err.(*SendError)
		if !ok {
			t.Errorf("%d: %v", c.status, err)
			continue
		}
		if e.Code != c.code || e.Retry != c.retry || e.After != c.after {
			t.Errorf("%d: %+v", c.status, *e)
		}
		for _, secret := range []string{secretKey, "pass", "SECRET", srv.URL} {
			if strings.Contains(e.Error(), secret) {
				t.Errorf("%d: error leaks %q: %s", c.status, secret, e.Error())
			}
		}
	}
}

func TestSendDoesNotFollowRedirects(t *testing.T) {
	other, reached := apprise(t, 200, nil)
	srv, _ := apprise(t, 307, http.Header{"Location": {other.URL + "/notify/k"}})
	err := send(t, Target{URL: srv.URL, Key: "k"}, msg)
	if Code(err) != "redirect" || len(*reached) != 0 {
		t.Errorf("%v, redirect target reached %d times", err, len(*reached))
	}
}

func TestSendConnectionProblems(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	err := send(t, Target{URL: closed.URL, Key: "secret-key"}, msg)
	if e, _ := err.(*SendError); e == nil || e.Code != "unreachable" || !e.Retry || strings.Contains(err.Error(), "secret-key") ||
		strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("closed server: %v", err)
	}

	stop := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-stop
	}))
	defer slow.Close()
	defer close(stop)
	c := NewClient(Target{URL: slow.URL, Key: "k"})
	c.http.Timeout = 100 * time.Millisecond
	// The message may have arrived: not sent again.
	if e, _ := c.Send(context.Background(), msg).(*SendError); e == nil || e.Code != "timeout" || e.Retry {
		t.Errorf("slow server: %+v", e)
	}

	// The port answers but TLS never starts: nothing was sent, so try again.
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() {
		for {
			conn, err := silent.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	c = NewClient(Target{URL: "https://" + silent.Addr().String(), Key: "k"})
	c.http.Transport.(*http.Transport).TLSHandshakeTimeout = 100 * time.Millisecond
	if e, _ := c.Send(context.Background(), msg).(*SendError); e == nil || e.Code != "timeout" || !e.Retry {
		t.Errorf("no TLS handshake: %+v", e)
	}

	endless := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			if _, err := w.Write(make([]byte, 1<<16)); err != nil {
				return
			}
		}
	}))
	defer endless.Close()
	start := time.Now()
	if err := send(t, Target{URL: endless.URL, Key: "k"}, msg); err != nil || time.Since(start) > 5*time.Second {
		t.Errorf("endless answer: %v after %v", err, time.Since(start))
	}
}

func TestRefusedAddresses(t *testing.T) {
	// Apprise usually runs on the same host or in the LAN: allowed. Cloud
	// metadata services, multicast and "any" addresses are not.
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "10.0.0.5": true, "172.17.0.2": true, "192.168.1.10": true, "fd12::1": true,
		"8.8.8.8": true, "2001:db8::1": true,
		"169.254.169.254": false, "::ffff:169.254.169.254": false, "fe80::1": false, "fd00:ec2::254": false,
		"100.100.100.200": false, "0.0.0.0": false, "::": false, "224.0.0.1": false, "ff02::1": false, "255.255.255.255": false,
	} {
		if got := allowed(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: allowed=%v", addr, got)
		}
	}
	for _, url := range []string{"http://169.254.169.254", "http://[fd00:ec2::254]"} {
		if err := send(t, Target{URL: url, Key: "k"}, msg); Code(err) != "blocked" {
			t.Errorf("%s: %v", url, err)
		}
	}
}
