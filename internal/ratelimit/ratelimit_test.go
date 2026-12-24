package ratelimit

import (
	"strconv"
	"testing"
	"time"
)

func TestKeyedBurstAndRefill(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewKeyed(time.Minute, 3)
	l.now = func() time.Time { return now }
	for i := range 3 {
		if !l.Allow("a") {
			t.Fatalf("burst %d refused", i)
		}
	}
	if l.Allow("a") {
		t.Fatal("over the burst")
	}
	if !l.Allow("b") {
		t.Fatal("keys share a bucket")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("one token per interval expected")
	}
}

// Keys come from requests: the memory they take is bounded.
func TestKeyedForgetsIdleAndLimitsKeys(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewKeyed(time.Second, 2)
	l.now = func() time.Time { return now }
	for i := range maxKeys + 500 {
		l.Allow(strconv.Itoa(i))
	}
	if n := len(l.m); n > maxKeys {
		t.Fatalf("%d keys kept", n)
	}
	now = now.Add(time.Hour)
	l.Allow("fresh")
	for range maxKeys {
		l.Allow("fresh")
	}
	if n := len(l.m); n > maxKeys {
		t.Fatalf("%d keys kept", n)
	}
}
