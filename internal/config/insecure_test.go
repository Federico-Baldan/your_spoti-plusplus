package config

import "testing"

// Plain HTTP beyond this machine sends the session cookie in the clear.
func TestPlainHTTPBeyondThisMachineIsFlagged(t *testing.T) {
	for base, want := range map[string]bool{
		"http://127.0.0.1:8080":       false,
		"http://127.1.2.3":            false,
		"http://[::1]:8080":           false,
		"http://localhost:8080":       false,
		"https://music.example.com":   false,
		"http://music.example.com":    true,
		"http://192.0.2.10:8080":      true,
		"HTTP://music.example.com":    true,
		"http://localhost.example.io": true,
	} {
		if got := (&Config{BaseURL: base}).PlainHTTPExposed(); got != want {
			t.Errorf("%s: %v", base, got)
		}
	}
}
