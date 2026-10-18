package calendar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Fetch makes an unconditional GET, bounded across redirects and body reads.
func Fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("公開CSVのHTTP取得に失敗しました（通信・タイムアウト）")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("公開CSVのHTTP応答が不正です: %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, errors.New("公開CSVの本文を取得できませんでした")
	}
	if len(raw) == 0 || len(raw) > MaxBytes {
		return nil, errors.New("CSVのサイズが不正です（上限5 MiB）")
	}
	return raw, nil
}

func (s Store) FetchImport(ctx context.Context) (int64, error) {
	started := time.Now().UTC()
	raw, err := Fetch(ctx, &http.Client{Timeout: 30 * time.Second}, SourceURL)
	if err != nil {
		return 0, s.RecordFailure(started, err)
	}
	return s.Import(ctx, raw)
}

func (s Store) RecordFailure(started time.Time, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO import_runs
 (source_url,started_at,finished_at,status,error_message) VALUES (?,?,?,'failed',?)`, SourceURL, started, time.Now().UTC(), cause.Error())
	return errors.Join(cause, err)
}
