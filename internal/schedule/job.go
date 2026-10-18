package schedule

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Run records a job independently of the import transaction. Generation is
// attempted even after acquisition failure, using the last valid data and plans.
func (s Store) Run(ctx context.Context, now time.Time, trigger string, fetch func(context.Context) (int64, error)) (int64, error) {
	if trigger != "manual" && trigger != "scheduler" && trigger != "startup" {
		return 0, fmt.Errorf("invalid job trigger")
	}
	r, err := s.DB.ExecContext(ctx, "INSERT INTO job_runs (trigger_name,started_at) VALUES (?,?)", trigger, now.UTC())
	if err != nil {
		return 0, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	importStatus := "skipped"
	var importErr error
	if fetch != nil {
		_, importErr = fetch(ctx)
		importStatus = "success"
		if importErr != nil {
			importStatus = "failed"
		}
	}
	// Use a fresh timeout so an expired acquisition context does not stop generation.
	genCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	count, genErr := s.Generate(genCtx, now)
	status := "success"
	if genErr != nil {
		status = "failed"
	}
	var message any
	if importErr != nil || genErr != nil {
		message = fmt.Sprintf("import=%s generation=%s; 詳細はコマンド出力を確認", importStatus, status)
	}
	recordCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	_, recordErr := s.DB.ExecContext(recordCtx, `UPDATE job_runs SET finished_at=?,import_status=?,generation_status=?,generated_count=?,error_message=? WHERE id=?`, time.Now().UTC(), importStatus, status, count, message, id)
	return count, errors.Join(importErr, genErr, recordErr)
}
