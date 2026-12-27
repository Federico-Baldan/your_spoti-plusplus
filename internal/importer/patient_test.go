package importer

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

func TestImportWaitsOutAPauseAndGoesOn(t *testing.T) {
	calls := 0
	v, err := patient(context.Background(), func() (int, error) {
		if calls++; calls < 3 {
			return 0, &spotify.Error{Status: http.StatusTooManyRequests, Reason: spotify.ReasonBudget, RetryAfter: time.Millisecond}
		}
		return 7, nil
	})
	if v != 7 || err != nil || calls != 3 {
		t.Fatal(v, err, calls)
	}
	other := errors.New("broken")
	if _, err := patient(context.Background(), func() (int, error) { return 0, other }); err != other {
		t.Error(err)
	}
}
