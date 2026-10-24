package views

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/calendar"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
)

// Intercept the first metadata read, after the initial visit rows have closed.
// Channels make the concurrent commit deterministic without sleeps.
type gatedQueryer struct {
	queryer
	once      sync.Once
	reached   chan struct{}
	committed chan error
	fail      error
}

func (q *gatedQueryer) QueryContext(ctx context.Context, sql string, args ...any) (*sql.Rows, error) {
	if strings.HasPrefix(sql, "SELECT s.id,s.status") {
		var err error
		q.once.Do(func() {
			if q.reached != nil {
				close(q.reached)
				select {
				case err = <-q.committed:
				case <-ctx.Done():
					err = ctx.Err()
				}
			}
		})
		if err != nil {
			return nil, err
		}
		if q.fail != nil {
			return nil, q.fail
		}
	}
	return q.queryer.QueryContext(ctx, sql, args...)
}

func TestMySQLVisitSnapshot(t *testing.T) {
	addr := os.Getenv("TEST_MYSQL_ADDR")
	if addr == "" {
		t.Skip("make integration-test")
	}
	config := mysql.NewConfig()
	config.Net, config.Addr, config.User, config.Passwd, config.DBName = "tcp", addr, "gomi_test", "gomi_test_local", "gomi_support_test"
	config.ParseTime = true
	db, err := database.Open(config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_case_events", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets"} {
		exec("DELETE FROM " + table)
	}
	raw, err := os.ReadFile("../../data/reference/chuo_gomitoshigen_20261011.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (calendar.Store{DB: db}).Import(ctx, raw); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC)
	if err = (schedule.Store{DB: db}).Seed(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err = (schedule.Store{DB: db}).Generate(ctx, now); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM visits WHERE household_id=1 AND visit_date='2026-10-19'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db}
	filter := VisitFilter{ID: id, Date: "2026-10-19"}
	for _, role := range []string{"desk", "field"} {
		for _, change := range []string{"pause", "report"} {
			t.Run(role+"/"+change, func(t *testing.T) {
				exec("DELETE FROM followup_case_events")
				exec("DELETE FROM followup_cases")
				exec("DELETE FROM visit_reports")
				exec("DELETE FROM suspensions")
				exec("UPDATE visits SET schedule_status='scheduled',result=NULL,performed_at=NULL WHERE id=?", id)
				exec("INSERT INTO suspensions (visit_id,requester_type,requester_name,received_method,received_at,received_by,created_at) VALUES (?,'resident','','phone',?,1,?)", id, now, now)
				reached, committed := make(chan struct{}), make(chan error, 1)
				go func() {
					select {
					case <-reached:
					case <-ctx.Done():
						committed <- ctx.Err()
						return
					}
					tx, e := db.BeginTx(ctx, nil)
					if e != nil {
						committed <- e
						return
					}
					defer tx.Rollback()
					run := func(query string, args ...any) {
						if e == nil {
							_, e = tx.ExecContext(ctx, query, args...)
						}
					}
					if change == "pause" {
						run("UPDATE visits SET schedule_status='suspended' WHERE id=?", id)
						run("UPDATE suspensions SET status='applied',decided_by=1,decided_at=?,version=2 WHERE visit_id=?", now, id)
					} else {
						run("UPDATE visits SET result='no_waste',performed_at=? WHERE id=?", now, id)
						run("INSERT INTO visit_reports (visit_id,input_hash,result,performed_at,reason,note,request_followup,reported_by,reported_at) VALUES (?,REPEAT('a',64),'no_waste',?,'not_present','',TRUE,4,?)", id, now, now)
						run("INSERT INTO followup_cases (visit_id,requested,schedule_report_mismatch,created_at) VALUES (?,TRUE,FALSE,?)", id, now)
					}
					if e == nil {
						e = tx.Commit()
					}
					committed <- e
				}()
				out, e := store.visitSnapshot(ctx, func(q queryer) (any, error) {
					return readVisits(ctx, &gatedQueryer{queryer: q, reached: reached, committed: committed}, role, 4, filter, now)
				})
				if e != nil {
					t.Fatal(e)
				}
				inspect := func(out any) (PublicVisit, *ReportView) {
					t.Helper()
					if role == "field" {
						v := out.([]FieldVisit)
						if len(v) != 1 {
							t.Fatal("missing field visit")
						}
						return v[0].PublicVisit, v[0].Report
					}
					v := out.([]DeskVisit)
					if len(v) != 1 {
						t.Fatal("missing desk visit")
					}
					return v[0].PublicVisit, v[0].Report
				}
				v, r := inspect(out)
				if v.Status != "scheduled" || v.Result != nil || v.SuspensionStatus == nil || *v.SuspensionStatus != "pending" || v.FollowupStatus != nil || r != nil {
					t.Errorf("mixed snapshot: visit=%+v report=%+v", v, r)
				}
				fresh, e := store.Visits(ctx, role, 4, filter, now)
				if e != nil {
					t.Fatal(e)
				}
				v, r = inspect(fresh)
				if change == "pause" {
					if v.Status != "suspended" || v.SuspensionStatus == nil || *v.SuspensionStatus != "applied" {
						t.Fatal("missing committed pause")
					}
				} else {
					if v.Result == nil || r == nil || v.FollowupStatus == nil {
						t.Fatal("missing committed report")
					}
				}
			})
		}
	}
	t.Run("other assignee", func(t *testing.T) {
		out, e := store.Visits(ctx, "field", 3, filter, now)
		if !errors.Is(e, sql.ErrNoRows) || out != nil {
			t.Fatalf("out=%v error=%v", out, e)
		}
	})
	t.Run("metadata error returns no partial data and releases connection", func(t *testing.T) {
		want := errors.New("read failed")
		out, e := store.visitSnapshot(ctx, func(q queryer) (any, error) {
			return readVisits(ctx, &gatedQueryer{queryer: q, fail: want}, "desk", 1, filter, now)
		})
		if !errors.Is(e, want) || out != nil {
			t.Fatalf("out=%v error=%v", out, e)
		}
		if db.Stats().InUse != 0 {
			t.Fatal("connection leaked")
		}
	})
}
