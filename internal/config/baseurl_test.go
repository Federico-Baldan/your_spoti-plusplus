package config

import "testing"

// Spotify accepts http redirect URIs only for loopback IPs, not "localhost".
func TestDefaultBaseURL(t *testing.T) {
	t.Setenv("BASE_URL", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "http://127.0.0.1:8080" {
		t.Fatalf("BaseURL %q", c.BaseURL)
	}
}
