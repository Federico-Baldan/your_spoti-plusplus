package httpapi

import (
	"net/http"
	"time"
)

// BodyDeadline gives the body of a request d to arrive, so that a client
// cannot hold a connection by sending it byte by byte. It does not limit how
// long the answer takes: the server drops the deadline once the body is read.
// Handlers of large uploads allow more with AllowSlowBody.
func BodyDeadline(d time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only with a body: without one the server is already reading to
		// notice a disconnect, and a deadline would cancel the request.
		if r.ContentLength != 0 {
			AllowSlowBody(w, d)
		}
		next.ServeHTTP(w, r)
	})
}

// AllowSlowBody lets the body of this request take d from now. Call it before
// reading the body.
func AllowSlowBody(w http.ResponseWriter, d time.Duration) {
	// fails only for writers without a connection (tests with a recorder)
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(d))
}
