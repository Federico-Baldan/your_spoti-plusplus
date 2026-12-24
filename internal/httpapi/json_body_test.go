package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A request body is one JSON value: what follows it is not silently dropped.
func TestDecodeJSONRefusesTrailingData(t *testing.T) {
	for body, ok := range map[string]bool{
		`{"a":1}`:            true,
		"{\"a\":1}\n \t\r\n": true,
		`{"a":1}{"a":2}`:     false,
		`{"a":1} garbage`:    false,
		`{"a":1}]`:           false,
		``:                   false,
	} {
		for name, decode := range map[string]func(*http.Request, any) error{"DecodeJSON": DecodeJSON, "decodeStrict": decodeStrict} {
			var v struct {
				A int `json:"a"`
			}
			err := decode(httptest.NewRequest("POST", "/", strings.NewReader(body)), &v)
			if (err == nil) != ok {
				t.Errorf("%s(%q): %v", name, body, err)
			}
		}
	}
}
