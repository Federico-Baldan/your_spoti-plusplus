package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Only taking the flag from an admin can leave the server without one.
func TestDemotingAnAccountThatIsNoAdmin(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET admin = (id = $1)`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	put := func(id string) (int, map[string]any) {
		return send(t, http.MethodPut, e.srv.URL+"/api/admin/"+id, "application/json", strings.NewReader(`{"status":false}`))
	}
	if status, body := put(other.ID); status != http.StatusNoContent {
		t.Errorf("not an admin: %d %v", status, body)
	}
	if status, body := put("nobody"); status != http.StatusNotFound {
		t.Errorf("unknown account: %d %v", status, body)
	}
	if status, body := put(e.user.ID); status != http.StatusBadRequest || body["code"] != "CANNOT_HAVE_ZERO_ADMIN" {
		t.Errorf("last admin: %d %v", status, body)
	}
}
