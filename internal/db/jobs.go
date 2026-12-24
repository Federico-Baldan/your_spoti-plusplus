package db

import (
	"context"
	"time"
)

// SetJobFailed records that a background job of the user fails; the time of
// the first failure in a row is kept.
func SetJobFailed(ctx context.Context, q Querier, job, userID string, at time.Time) error {
	_, err := q.Exec(ctx, `INSERT INTO job_failures (job, user_id, failed_at) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, job, userID, at)
	return err
}

// ClearJobFailed records that the job works.
func ClearJobFailed(ctx context.Context, q Querier, job, userID string) error {
	_, err := q.Exec(ctx, `DELETE FROM job_failures WHERE job = $1 AND user_id = $2`, job, userID)
	return err
}
