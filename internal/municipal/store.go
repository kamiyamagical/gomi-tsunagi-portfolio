package municipal

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"gomi-support/internal/database"
	"io"
	"net/http"
	"time"
)

type Store struct{ DB *sql.DB }

func (s Store) Init(ctx context.Context) error {
	for _, m := range Sources() {
		_, e := s.DB.ExecContext(ctx, `INSERT INTO municipal_sources(id,municipality_code,kind,source_url,fetch_url,adapter) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE review_required=IF(fetch_url<>VALUES(fetch_url),TRUE,review_required),source_url=VALUES(source_url),fetch_url=VALUES(fetch_url),adapter=VALUES(adapter)`, m.SourceID, m.Code, m.Kind, m.SourceURL, m.FetchURL, m.Adapter)
		if e != nil {
			return e
		}
	}
	return nil
}

// Stage never publishes changed semantics. Approval is a distinct CLI operation.
func (s Store) Stage(ctx context.Context, raw []byte, d Document, now time.Time) (int64, error) {
	if e := d.Validate(); e != nil {
		return 0, e
	}
	if len(raw) == 0 || len(raw) > 20*1024*1024 {
		return 0, fmt.Errorf("原本は1バイト〜20MiBで指定してください")
	}
	source, _ := LookupSource(d.SourceID)
	if _, e := s.DB.ExecContext(ctx, `INSERT IGNORE INTO municipal_sources(id,municipality_code,kind,source_url,fetch_url,adapter) VALUES(?,?,?,?,?,?)`, source.SourceID, source.Code, source.Kind, source.SourceURL, source.FetchURL, source.Adapter); e != nil {
		return 0, e
	}
	doc, _ := json.Marshal(d)
	r, e := s.DB.ExecContext(ctx, `INSERT INTO municipal_datasets(source_id,content_hash,parser_version,semantic_hash,original,document,fetched_at) VALUES(?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)`, d.SourceID, Digest(raw), d.ParserVersion, d.SemanticHash(), raw, string(doc), now.UTC())
	if e != nil {
		return 0, e
	}
	return r.LastInsertId()
}
func (s Store) Approve(ctx context.Context, id int64, reviewer string, now time.Time) error {
	if len(reviewer) == 0 || len([]rune(reviewer)) > 100 {
		return fmt.Errorf("確認者を指定してください")
	}
	c, unlock, e := database.Lock(ctx, s.DB, "municipal-approve")
	if e != nil {
		return e
	}
	defer unlock()
	tx, e := c.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var raw []byte
	var source, contentHash string
	if e = tx.QueryRowContext(ctx, "SELECT source_id,document,content_hash FROM municipal_datasets WHERE id=? FOR UPDATE", id).Scan(&source, &raw, &contentHash); e != nil {
		return e
	}
	var latest sql.NullString
	if e = tx.QueryRowContext(ctx, "SELECT last_hash FROM municipal_sources WHERE id=? FOR UPDATE", source).Scan(&latest); e != nil {
		return e
	}
	if latest.Valid && latest.String != "" && latest.String != contentHash {
		return fmt.Errorf("取得済みの最新原本と一致しません。再変換・確認してください")
	}
	var d Document
	if e = json.Unmarshal(raw, &d); e != nil {
		return e
	}
	if e = d.Validate(); e != nil {
		return e
	}
	if len(d.Issues) > 0 {
		return fmt.Errorf("未解決の変換問題があります: %d件", len(d.Issues))
	}
	if d.License == "" || d.LicenseURL == "" {
		return fmt.Errorf("利用条件とその参照URLの確認が必要です")
	}
	if _, e = tx.ExecContext(ctx, "UPDATE municipal_datasets SET status='approved',reviewer=?,checked_at=? WHERE id=?", reviewer, now.UTC(), id); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE municipal_sources SET active_dataset_id=?,review_required=FALSE,last_parse_status='reviewed',last_parse_error='' WHERE id=?", id, source); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE municipal_datasets SET status='rejected',reviewer=?,checked_at=? WHERE source_id=? AND status='pending' AND id<>?", reviewer, now.UTC(), source, id); e != nil {
		return e
	}
	return tx.Commit()
}

type Snapshot struct {
	MunicipalityCode string        `json:"municipality_code"`
	SourceID         string        `json:"source_id"`
	SourceURL        string        `json:"source_url"`
	DatasetID        *int64        `json:"dataset_id"`
	LastFetchedAt    *time.Time    `json:"last_fetched_at"`
	LastFetchStatus  string        `json:"last_fetch_status"`
	LastError        string        `json:"last_error"`
	CheckedAt        *time.Time    `json:"checked_at"`
	Status           string        `json:"status"`
	Document         *Document     `json:"document"`
	PendingCount     int           `json:"pending_count"`
	Source           *Municipality `json:"source"`
	ParseStatus      string        `json:"parse_status"`
	ParseError       string        `json:"parse_error"`
	RuleCount        int           `json:"rule_count"`
	SourceRows       int           `json:"source_rows"`
}

func (s Store) Snapshots(ctx context.Context, now time.Time) ([]Snapshot, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT s.municipality_code,s.id,s.source_url,s.active_dataset_id,s.last_fetched_at,s.last_fetch_status,s.last_error,s.review_required,d.checked_at,d.document,s.last_parse_status,s.last_parse_error,s.last_rule_count,s.last_source_rows,(SELECT COUNT(*) FROM municipal_datasets p WHERE p.source_id=s.id AND p.status='pending') FROM municipal_sources s LEFT JOIN municipal_datasets d ON d.id=s.active_dataset_id ORDER BY s.municipality_code,s.id`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var reviewRequired bool
		var x Snapshot
		var raw []byte
		if e = rows.Scan(&x.MunicipalityCode, &x.SourceID, &x.SourceURL, &x.DatasetID, &x.LastFetchedAt, &x.LastFetchStatus, &x.LastError, &reviewRequired, &x.CheckedAt, &raw, &x.ParseStatus, &x.ParseError, &x.RuleCount, &x.SourceRows, &x.PendingCount); e != nil {
			return nil, e
		}
		if source, ok := LookupSource(x.SourceID); ok {
			x.Source = &source
		}
		x.Status = "unverified"
		if len(raw) > 0 {
			var d Document
			if e = json.Unmarshal(raw, &d); e != nil {
				return nil, e
			}
			x.Document = &d
			x.Status = "verified"
			today := now.In(Tokyo).Format(time.DateOnly)
			if d.PeriodStatus == "not_stated" {
				x.Status = "period_unknown"
			} else if today < d.ValidFrom || today >= d.ValidUntil {
				x.Status = "out_of_period"
			}
			if x.PendingCount > 0 || reviewRequired {
				x.Status = "review_required"
			}
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s Store) Document(ctx context.Context, id int64) (Document, error) {
	var d Document
	var raw []byte
	e := s.DB.QueryRowContext(ctx, "SELECT document FROM municipal_datasets WHERE id=? AND status='approved'", id).Scan(&raw)
	if e != nil {
		return d, e
	}
	e = json.Unmarshal(raw, &d)
	return d, e
}
func Fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "Gomitsunagi-local-research/1.0")
	res, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, 20*1024*1024+1))
	if e != nil {
		return nil, e
	}
	if len(raw) == 0 || len(raw) > 20*1024*1024 {
		return nil, fmt.Errorf("原本のサイズが不正です")
	}
	return raw, nil
}

// Refresh isolates failures and records content changes without approving them.
func (s Store) Refresh(ctx context.Context, now time.Time) error {
	return s.RefreshSources(ctx, now, &http.Client{Timeout: 30 * time.Second}, Sources())
}
func (s Store) RefreshSources(ctx context.Context, now time.Time, client *http.Client, sources []Municipality) error {
	if e := s.Init(ctx); e != nil {
		return e
	}
	var failures []error
	for _, m := range sources {
		fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		raw, e := Fetch(fetchCtx, client, m.FetchURL)
		cancel()
		status, msg, hash := "success", "", ""
		if e != nil {
			status = "failed"
			msg = string([]rune(e.Error())[:min(500, len([]rune(e.Error())))])
			failures = append(failures, fmt.Errorf("%s: %w", m.Code, e))
		} else {
			hash = Digest(raw)
		}
		_, recordErr := s.DB.ExecContext(ctx, `INSERT INTO municipal_fetch_runs(source_id,fetched_at,status,content_hash,error_message,original) VALUES(?,?,?,?,?,?)`, m.SourceID, now.UTC(), status, hash, msg, raw)
		if recordErr != nil {
			failures = append(failures, recordErr)
		}
		_, recordErr = s.DB.ExecContext(ctx, `UPDATE municipal_sources SET review_required=CASE WHEN ?='success' AND (last_hash IS NULL OR last_hash<>?) THEN TRUE ELSE review_required END,last_fetched_at=?,last_fetch_status=CASE WHEN ?='failed' THEN 'failed' WHEN last_hash IS NULL OR last_hash<>? THEN 'changed' ELSE 'success' END,last_hash=CASE WHEN ?='success' THEN ? ELSE last_hash END,last_error=? WHERE id=?`, status, hash, now.UTC(), status, hash, status, hash, msg, m.SourceID)
		if recordErr != nil {
			failures = append(failures, recordErr)
		}
		if e != nil {
			continue
		}
		parseStatus, parseError, ruleCount, sourceRows := "manual_review", "原本の個別確認が必要です。", 0, 0
		if m.Adapter == "csv" || m.Adapter == "chuo_csv" || m.Adapter == "html" {
			d, err := Prepare(m, raw)
			if err != nil {
				parseStatus = "failed"
				parseError = err.Error()
				failures = append(failures, fmt.Errorf("%s parse: %w", m.SourceID, err))
			} else {
				ruleCount = len(d.Rules)
				sourceRows = d.SourceRows
				id, err := s.Stage(ctx, raw, d, now)
				if err != nil {
					parseStatus = "failed"
					parseError = err.Error()
					failures = append(failures, err)
				} else {
					parseStatus = "pending"
					parseError = fmt.Sprintf("内容確認待ち。変換問題%d件", len(d.Issues))
					same, err := s.acceptEquivalent(ctx, id, d, now)
					if err != nil {
						failures = append(failures, err)
					} else if same {
						parseStatus = "unchanged"
						parseError = ""
					}
				}
			}
		}
		if len(parseError) > 1800 {
			parseError = string([]rune(parseError)[:min(500, len([]rune(parseError)))])
		}
		if _, err := s.DB.ExecContext(ctx, "UPDATE municipal_sources SET last_parse_status=?,last_parse_error=?,last_rule_count=?,last_source_rows=? WHERE id=?", parseStatus, parseError, ruleCount, sourceRows, m.SourceID); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Only already-reviewed, structurally identical semantics may advance without
// review. First imports, deletions, changed schedules and parse issues cannot.
func (s Store) acceptEquivalent(ctx context.Context, id int64, d Document, now time.Time) (bool, error) {
	if len(d.Issues) > 0 {
		return false, nil
	}
	c, unlock, e := database.Lock(ctx, s.DB, "municipal-approve")
	if e != nil {
		return false, e
	}
	defer unlock()
	tx, e := c.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	var oldHash, reviewer string
	e = tx.QueryRowContext(ctx, "SELECT d.semantic_hash,d.reviewer FROM municipal_sources s JOIN municipal_datasets d ON d.id=s.active_dataset_id WHERE s.id=? AND d.status='approved' FOR UPDATE", d.SourceID).Scan(&oldHash, &reviewer)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if oldHash != d.SemanticHash() {
		return false, nil
	}
	if _, e = tx.ExecContext(ctx, "UPDATE municipal_datasets SET status='approved',reviewer=?,checked_at=? WHERE id=?", reviewer, now.UTC(), id); e != nil {
		return false, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE municipal_sources SET active_dataset_id=?,review_required=FALSE WHERE id=?", id, d.SourceID); e != nil {
		return false, e
	}
	return true, tx.Commit()
}
