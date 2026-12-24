package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestSettingsRefuseFractionalNumberOfElements(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	status, _ := send(t, http.MethodPost, e.srv.URL+"/api/settings", "application/json", strings.NewReader(`{"nbElements":5.5}`))
	if status != http.StatusBadRequest {
		t.Fatalf("nbElements 5.5: %d", status)
	}
}
