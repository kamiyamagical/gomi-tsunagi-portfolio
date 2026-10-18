package calendar

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gomi-support/internal/database"
)

var ErrUnavailable = errors.New("collection data unavailable")

type Store struct{ DB *sql.DB }

type Rule struct {
	District  string `json:"district"`
	WasteType string `json:"waste_type"`
	Weekdays  []int  `json:"weekdays"`
}
type Dataset struct {
	ID          int64     `json:"id"`
	SourceURL   string    `json:"source_url"`
	ContentHash string    `json:"content_hash"`
	FetchedAt   time.Time `json:"fetched_at"`
	RecordCount int       `json:"record_count"`
}
type ImportStatus struct {
	LastSuccessAt time.Time `json:"last_success_at"`
	LastRunAt     time.Time `json:"last_run_at"`
	LastRunStatus string    `json:"last_run_status"`
	Stale         bool      `json:"stale"`
}
type Response struct {
	Items     []Rule       `json:"items"`
	Dataset   Dataset      `json:"dataset"`
	Import    ImportStatus `json:"import"`
	FetchedAt time.Time    `json:"fetched_at"`
}

func (s Store) Import(ctx context.Context, raw []byte) (datasetID int64, importErr error) {
	started := time.Now().UTC()
	failureReason := "DBへの保存に失敗しました"
	// Register first so a failed transaction is rolled back before recording failure.
	defer func() {
		if importErr == nil {
			return
		}
		recordCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, recordErr := s.DB.ExecContext(recordCtx, `INSERT INTO import_runs
			(source_url, started_at, finished_at, status, error_message) VALUES (?, ?, ?, 'failed', ?)`, SourceURL, started, time.Now().UTC(), failureReason)
		importErr = errors.Join(importErr, recordErr)
	}()
	rows, err := Parse(raw)
	if err != nil {
		failureReason = err.Error()
		return 0, err
	}
	c, unlock, err := database.Lock(ctx, s.DB, "calendar-import")
	if err != nil {
		return 0, err
	}
	defer unlock()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	var id int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM calendar_datasets WHERE content_hash = ?", hash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		result, err := tx.ExecContext(ctx, `INSERT INTO calendar_datasets
			(content_hash, source_url, original_csv, fetched_at, record_count) VALUES (?, ?, ?, ?, ?)`, hash, SourceURL, raw, started, len(rows))
		if err != nil {
			return 0, err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return 0, err
		}
		for i, row := range rows {
			days, _ := json.Marshal(row.Weekdays)
			original, _ := json.Marshal(row.Original)
			_, err = tx.ExecContext(ctx, `INSERT INTO collection_rules
				(dataset_id, source_row, district, chome, waste_type, weekdays, original_row) VALUES (?, ?, ?, ?, 'burnable', ?, ?)`, id, i+1, row.District, row.Chome, string(days), string(original))
			if err != nil {
				return 0, err
			}
		}
	} else if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE calendar_datasets SET active_slot = NULL WHERE active_slot = 1"); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE calendar_datasets SET active_slot = 1 WHERE id = ?", id); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO import_runs
		(dataset_id, source_url, started_at, finished_at, status) VALUES (?, ?, ?, ?, 'success')`, id, SourceURL, started, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Current reads one consistent DB snapshot; it never fetches the external CSV.
func (s Store) Current(ctx context.Context, now time.Time) (Response, error) {
	res := Response{Items: []Rule{}, FetchedAt: now.UTC()}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id, source_url, content_hash, fetched_at, record_count
		FROM calendar_datasets WHERE active_slot = 1`).Scan(&res.Dataset.ID, &res.Dataset.SourceURL, &res.Dataset.ContentHash, &res.Dataset.FetchedAt, &res.Dataset.RecordCount)
	if errors.Is(err, sql.ErrNoRows) {
		return res, ErrUnavailable
	}
	if err != nil {
		return res, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT district, waste_type, weekdays FROM collection_rules
		WHERE dataset_id = ? AND district IN ('勝どき', '月島', '佃')
		ORDER BY FIELD(district, '勝どき', '月島', '佃')`, res.Dataset.ID)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	for rows.Next() {
		var rule Rule
		var days []byte
		if err := rows.Scan(&rule.District, &rule.WasteType, &days); err != nil {
			return res, err
		}
		if err := json.Unmarshal(days, &rule.Weekdays); err != nil {
			return res, err
		}
		res.Items = append(res.Items, rule)
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	if len(res.Items) != 3 {
		return res, ErrUnavailable
	}
	err = tx.QueryRowContext(ctx, `SELECT finished_at FROM import_runs
		WHERE status = 'success' AND dataset_id = ? ORDER BY id DESC LIMIT 1`, res.Dataset.ID).Scan(&res.Import.LastSuccessAt)
	if err != nil {
		return res, err
	}
	err = tx.QueryRowContext(ctx, "SELECT finished_at, status FROM import_runs ORDER BY id DESC LIMIT 1").Scan(&res.Import.LastRunAt, &res.Import.LastRunStatus)
	if err != nil {
		return res, err
	}
	res.Import.Stale = now.Sub(res.Import.LastSuccessAt) >= 72*time.Hour
	return res, tx.Commit()
}
