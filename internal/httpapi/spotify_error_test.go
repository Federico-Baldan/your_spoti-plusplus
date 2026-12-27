package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// The web app takes a 401 as the end of its own session and goes to the login.
// A 401 of Spotify, also one of its token endpoint, is not that.
func TestSpotifyRefusingIsNotTheEndOfTheSession(t *testing.T) {
	refused := &spotify.Error{Status: http.StatusUnauthorized, Message: "invalid_client"}
	for _, err := range []error{refused, fmt.Errorf("%w: %w", spotify.ErrRefreshFailed, refused)} {
		var out *Error
		if !errors.As(spotifyError(err), &out) || out.Status != http.StatusBadGateway {
			t.Errorf("%v: %v", err, spotifyError(err))
		}
	}
}
