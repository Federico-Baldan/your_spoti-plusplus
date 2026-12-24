// Package ratelimit keeps one token bucket per key (a client address, a user).
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// maxKeys bounds the memory: keys can come from anonymous requests.
const maxKeys = 4096

// Keyed limits every key to burst actions at once, then one per interval.
type Keyed struct {
	every time.Duration
	burst int
	now   func() time.Time

	mu sync.Mutex
	m  map[string]*rate.Limiter
}

// NewKeyed returns a limiter with one bucket of size burst per key.
func NewKeyed(every time.Duration, burst int) *Keyed {
	return &Keyed{every: every, burst: burst, now: time.Now, m: map[string]*rate.Limiter{}}
}

// Allow takes one token of key and reports whether there was one.
func (k *Keyed) Allow(key string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	l := k.m[key]
	if l == nil {
		if len(k.m) >= maxKeys {
			k.forget(now)
		}
		l = rate.NewLimiter(rate.Every(k.every), k.burst)
		k.m[key] = l
	}
	return l.AllowN(now, 1)
}

// forget drops the full buckets (they say nothing), and everything when that
// frees nothing: more than maxKeys active keys are not tracked one by one.
func (k *Keyed) forget(now time.Time) {
	for key, l := range k.m {
		if l.TokensAt(now) >= float64(k.burst) {
			delete(k.m, key)
		}
	}
	if len(k.m) >= maxKeys {
		clear(k.m)
	}
}
