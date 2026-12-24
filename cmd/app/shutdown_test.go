package main

import (
	"net"
	"net/http"
	"testing"
	"time"
)

// A request that outlasts the grace period (an export download) is cut off, so
// it gives back its database connection before the process is killed.
func TestStopServerCutsOffLongRequests(t *testing.T) {
	started, ended := make(chan struct{}), make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(ended)
	})}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	go func() {
		if resp, err := http.Get("http://" + l.Addr().String()); err == nil {
			resp.Body.Close()
		}
	}()
	<-started
	stopServer(srv, 100*time.Millisecond)
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		_ = srv.Close()
		t.Fatal("the request is still running")
	}
}
