package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/access"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
	"gomi-support/internal/views"
)

func readTestFixture(t *testing.T) (*sql.DB, context.Context, time.Time, func(int)) {
	addr := os.Getenv("TEST_MYSQL_ADDR")
	if addr == "" {
		t.Skip("make integration-test")
	}
	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = addr
	cfg.User = "gomi_test"
	cfg.Passwd = "gomi_test_local"
	cfg.DBName = "gomi_support_test"
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	db, err := database.Open(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); must(err) }
	ctx := context.Background()
	must(database.Migrate(ctx, db))
	for _, table := range []string{"followup_case_events", "plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets", "municipal_fetch_runs", "municipal_datasets", "municipal_sources"} {
		exec("DELETE FROM " + table)
	}
	exec("INSERT INTO accounts(id,login_name,display_name,role,active) VALUES(1,'bench','架空窓口','desk',TRUE)")
	exec("INSERT INTO account_municipalities(account_id,municipality_code) VALUES(1,'13102')")
	exec("INSERT INTO municipal_sources(id,municipality_code,kind,source_url,fetch_url,adapter) VALUES('bench','13102','schedule','https://example.invalid','https://example.invalid','test')")
	doc := municipal.Document{SourceID: "bench", MunicipalityCode: "13102", ValidFrom: "2020-01-01", ValidUntil: "2099-01-01", Rules: []municipal.Rule{{AreaKey: "test", CategoryID: "burnable", CategoryLabel: "可燃", Schedule: municipal.Recurrence{Kind: "weekly", Weekdays: []int{1}}}}}
	raw, err := json.Marshal(doc)
	must(err)
	exec("INSERT INTO municipal_datasets(id,source_id,content_hash,parser_version,semantic_hash,original,document,status,fetched_at) VALUES(1,'bench','bench','bench','bench','bench',?,'approved','2026-10-24')", string(raw))
	exec("UPDATE municipal_sources SET active_dataset_id=1 WHERE id='bench'")
	actor := access.With(ctx, 1, "desk")
	now := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	previous := 0
	seed := func(n int) {
		tx, err := db.Begin()
		must(err)
		for i := previous + 1; i <= n; i++ {
			_, err = tx.Exec("INSERT INTO households(id,label,district,building_address,room,collection_point,work_notes,contact_method,private_contact,no_waste_action) VALUES(?,?,'test','架空住所','','玄関','','phone','架空','report_only')", i, fmt.Sprintf("架空世帯%d", i))
			must(err)
			_, err = tx.Exec("INSERT INTO support_plans(id,household_id,waste_type,weekdays,valid_from,valid_until,municipal_dataset_id,area_key) VALUES(?,?,'burnable','[1]','2020-01-01','2099-01-01',1,'test')", i, i)
			must(err)
			_, err = tx.Exec("INSERT INTO visits(id,household_id,plan_id,waste_type,visit_date,result,created_at) VALUES(?,?,?,'burnable','2026-10-24','no_waste','2026-10-24')", i, i, i)
			must(err)
			_, err = tx.Exec("INSERT INTO visit_reports(visit_id,input_hash,result,reason,note,request_followup,reported_by,reported_at) VALUES(?,'bench','no_waste','not_present','',TRUE,1,'2026-10-24')", i)
			must(err)
			_, err = tx.Exec("INSERT INTO followup_cases(id,visit_id,requested,schedule_report_mismatch,created_at,owner_id,due_at) VALUES(?,?,TRUE,FALSE,'2026-10-24',1,'2026-10-23')", i, i)
			must(err)
		}
		must(tx.Commit())
		previous = n

	}
	return db, actor, now, seed
}

// Run explicitly against compose.test.yaml; never against a development database.
func TestMySQLReadPerformance(t *testing.T) {
	if os.Getenv("RUN_READ_PERFORMANCE") != "1" {
		t.Skip("set RUN_READ_PERFORMANCE=1 for the isolated read benchmark")
	}
	db, actor, now, seed := readTestFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	selects := func() int {
		var name, value string
		must(db.QueryRow("SHOW SESSION STATUS LIKE 'Com_select'").Scan(&name, &value))
		n, err := strconv.Atoi(value)
		must(err)
		return n
	}
	measure := func(n int, name string, fn func() error) {
		t.Helper()
		must(fn())
		times := []float64{}
		count := 0
		for i := 0; i < 5; i++ {
			before := selects()
			start := time.Now()
			must(fn())
			times = append(times, float64(time.Since(start).Microseconds())/1000)
			count = selects() - before
		}
		sort.Float64s(times)
		t.Logf("READ_PERF n=%d operation=%s selects=%d median_ms=%.3f", n, name, count, times[2])
	}
	for _, n := range []int{10, 100, 1000} {
		seed(n)
		measure(n, "household", func() error {
			h, e := (views.Store{DB: db}).Household(actor, 1)
			if e == nil && len(h.Plans) != 1 {
				t.Fatal("wrong plans")
			}
			return e
		})
		measure(n, "plans", func() error {
			p, e := (schedule.Store{DB: db}).Plans(actor)
			if e == nil && len(p) != n {
				t.Fatal("wrong plans count")
			}
			return e
		})
		measure(n, "cases", func() error {
			c, counts, e := (Store{DB: db}).CaseList(actor, "open", "all", now)
			if e == nil && (len(c) != n || counts["overdue"] != n) {
				t.Fatal("wrong cases")
			}
			return e
		})
		measure(n, "case_detail", func() error {
			c, e := (Store{DB: db}).CaseDetail(actor, 1, now)
			if e == nil && (c.ID != 1 || !c.OwnerAvailable) {
				t.Fatal("wrong case")
			}
			return e
		})
	}
}
