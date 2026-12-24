package oauth_test

import (
	"context"
	"testing"
)

// A client may register several redirect URIs. The list of connections must
// name the one that received the approval, not the first one registered: a
// client could put an honest-looking address first.
func TestConnectionShowsTheRedirectHostInUse(t *testing.T) {
	a := newApp(t)
	c := a.newClient("", "https://honest.example/cb", "https://other.example/cb")
	c.redirect = "https://other.example/cb"
	cookie := a.session(a.admin)

	code, verifier := a.code(c, cookie)
	a.issued(a.token(c, codeForm(c, code, verifier)))

	list := a.connections(cookie)
	if len(list) != 1 || list[0].RedirectHost != "other.example" {
		t.Fatalf("connections: %+v", list)
	}

	// A grant from before the address was stored names every candidate.
	if _, err := a.pool.Exec(context.Background(), `UPDATE oauth_grants SET redirect_uri = ''`); err != nil {
		t.Fatal(err)
	}
	if list = a.connections(cookie); len(list) != 1 || list[0].RedirectHost != "honest.example, other.example" {
		t.Fatalf("connections without a stored address: %+v", list)
	}
}
