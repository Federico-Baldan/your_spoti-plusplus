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
	calls, pauses := 0, 0
	paused := func(until time.Time) {
		if !until.IsZero() {
			pauses++
		}
	}
	v, err := patient(context.Background(), paused, func() (int, error) {
		if calls++; calls < 3 {
			return 0, &spotify.Error{Status: http.StatusTooManyRequests, Reason: spotify.ReasonBudget, RetryAfter: time.Millisecond}
		}
		return 7, nil
	})
	if v != 7 || err != nil || calls != 3 || pauses != 2 {
		t.Fatal(v, err, calls, pauses)
	}
	other := errors.New("broken")
	if _, err := patient(context.Background(), paused, func() (int, error) { return 0, other }); err != other {
		t.Error(err)
	}
}
