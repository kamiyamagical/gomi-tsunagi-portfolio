package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"net/http"
	"net/http/httptest"
	"sync"
)

func TestMySQLImport(t *testing.T) {
	addr := os.Getenv("TEST_MYSQL_ADDR")
	if addr == "" {
		t.Skip("run make integration-test for isolated MySQL")
	}
	c := mysql.NewConfig()
	c.Net = "tcp"
	c.Addr = addr
	c.User = "gomi_test"
	c.Passwd = "gomi_test_local"
	c.DBName = "gomi_support_test"
	c.ParseTime = true
	c.Loc = time.UTC
	db, err := database.Open(c.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	// This account has access only to the disposable test database.
	for _, table := range []string{"plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_case_events", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets"} {
		if _, err := db.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			t.Fatal(err)
		}
	}
	s := Store{DB: db}
	if _, err := s.Current(ctx, time.Now()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("empty: %v", err)
	}
	raw := fixture(t)
	fixtureServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
			t.Error("conditional GET")
		}
		_, _ = w.Write(raw)
	}))
	defer fixtureServer.Close()
	fetched, err := Fetch(ctx, fixtureServer.Client(), fixtureServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.Import(ctx, fetched)
	if err != nil {
		t.Fatal(err)
	}
	fetched, err = Fetch(ctx, fixtureServer.Client(), fixtureServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := s.Import(ctx, fetched)
	if err != nil || id != id2 {
		t.Fatalf("duplicate: %d %d %v", id, id2, err)
	}
	for table, want := range map[string]int{"calendar_datasets": 1, "collection_rules": 56, "import_runs": 2} {
		var got int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s=%d want %d: %v", table, got, want, err)
		}
	}
	var original []byte
	if err := db.QueryRowContext(ctx, "SELECT original_csv FROM calendar_datasets WHERE id=?", id).Scan(&original); err != nil || !bytes.Equal(original, raw) {
		t.Fatal("original bytes not preserved", err)
	}
	rows, err := db.QueryContext(ctx, "SELECT original_row FROM collection_rules WHERE dataset_id=?", id)
	if err != nil {
		t.Fatal(err)
	}
	newlines := 0
	for rows.Next() {
		var rawJSON []byte
		var cells []string
		if err := rows.Scan(&rawJSON); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(rawJSON, &cells); err != nil {
			t.Fatal(err)
		}
		for _, cell := range cells {
			if strings.Contains(cell, "\n") {
				newlines++
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if newlines != 1 {
		t.Fatalf("stored newlines=%d", newlines)
	}
	view, err := s.Current(ctx, time.Now())
	if err != nil || len(view.Items) != 3 || view.Import.Stale {
		t.Fatalf("view: %+v %v", view, err)
	}
	if _, err := s.Import(ctx, []byte("invalid")); err == nil {
		t.Fatal("bad import succeeded")
	}
	view, err = s.Current(ctx, time.Now())
	if err != nil || view.Dataset.ID != id || view.Import.LastRunStatus != "failed" {
		t.Fatalf("previous version not retained: %+v %v", view, err)
	}

	// Stage 2: real MySQL unique constraints, boundaries and immutable existing visits.
	now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
	schedules := schedule.Store{DB: db}
	if err := schedules.Seed(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := schedules.Seed(ctx, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"accounts": 6, "households": 10, "support_plans": 10, "household_access_grants": 2} {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil || n != want {
			t.Fatalf("seed %s %d %v", table, n, err)
		}
	}
	plans, err := schedules.Plans(ctx)
	if err != nil || len(plans) != 10 {
		t.Fatalf("plans %v", err)
	}
	for _, p := range plans {
		if p.NeedsReview {
			t.Fatal("agreed subset falsely marked for review")
		}
	}
	n, err := schedules.Generate(ctx, now)
	if err != nil || n != 70 {
		t.Fatalf("initial generation=%d want=70 err=%v", n, err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE visits SET schedule_status='suspended',result='collected' WHERE household_id=1 AND visit_date='2026-10-12'"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, e := schedules.Generate(ctx, now)
			if e != nil || n != 0 {
				t.Errorf("repeat/concurrent generation %d %v", n, e)
			}
		}()
	}
	wg.Wait()
	var count int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM visits WHERE schedule_status='suspended' AND result='collected'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("existing changed: %d %v", count, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM visits v JOIN support_plans p ON p.id=v.plan_id WHERE v.visit_date<p.valid_from OR v.visit_date>=p.valid_until OR v.visit_date<'2026-10-12' OR v.visit_date>='2026-11-09'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("out of bounds %d %v", count, err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(304) }))
	defer server.Close()
	n, err = schedules.Run(ctx, now.AddDate(0, 0, 7), "scheduler", func(ctx context.Context) (int64, error) {
		_, e := Fetch(ctx, server.Client(), server.URL)
		return 0, s.RecordFailure(time.Now(), e)
	})
	if err == nil || n == 0 {
		t.Fatalf("failed fetch must still extend visits: %d %v", n, err)
	}
	var is, gs string
	if err = db.QueryRowContext(ctx, "SELECT import_status,generation_status FROM job_runs ORDER BY id DESC LIMIT 1").Scan(&is, &gs); err != nil || is != "failed" || gs != "success" {
		t.Fatalf("job %s %s %v", is, gs, err)
	}
	view, err = s.Current(ctx, time.Now())
	if err != nil || view.Dataset.ID != id || view.Import.LastRunStatus != "failed" {
		t.Fatal("HTTP failure did not preserve version", err)
	}

	// A valid new version switches atomically, while keeping all prior rows.
	changed := changedCSV(t, func(r [][]string) [][]string {
		for _, v := range r {
			if v[2] == "佃" {
				v[4] = "月曜日・木曜日"
			}
		}
		return r
	})
	// Fail after inserting the first row of a new version: none of it may remain.
	_, err = db.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE collection_rules ADD CONSTRAINT stage1_fail_insert CHECK (source_row <> 2 OR dataset_id = %d)`, id))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("ALTER TABLE collection_rules DROP CHECK stage1_fail_insert") })
	if _, err := s.Import(ctx, changed); err == nil {
		t.Fatal("injected failure was ignored")
	}
	if _, err := db.ExecContext(ctx, "ALTER TABLE collection_rules DROP CHECK stage1_fail_insert"); err != nil {
		t.Fatal(err)
	}
	view, err = s.Current(ctx, time.Now())
	if err != nil || view.Dataset.ID != id || view.Import.LastRunStatus != "failed" {
		t.Fatalf("rollback: %+v %v", view, err)
	}
	for table, want := range map[string]int{"calendar_datasets": 1, "collection_rules": 56} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&count); err != nil || count != want {
			t.Fatalf("partial import left in %s: %d %v", table, count, err)
		}
	}
	id3, err := s.Import(ctx, changed)
	if err != nil || id3 == id {
		t.Fatalf("new version: %d %v", id3, err)
	}
	view, err = s.Current(ctx, time.Now().Add(73*time.Hour))
	if err != nil || view.Dataset.ID != id3 || !view.Import.Stale {
		t.Fatalf("new version/stale: %+v %v", view, err)
	}

	plans, err = schedules.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plans {
		if p.NeedsReview != (p.District == "佃") {
			t.Fatalf("review scope %+v", p)
		}
	}
	n, err = schedules.Generate(ctx, now.AddDate(0, 0, 14))
	if err != nil || n == 0 {
		t.Fatalf("generation after change %d %v", n, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM visits v JOIN households h ON h.id=v.household_id WHERE h.district='佃' AND DAYOFWEEK(v.visit_date) NOT IN (4,7)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("agreed days changed %d %v", count, err)
	}
	unrelated := changedCSV(t, func(r [][]string) [][]string {
		for _, v := range r {
			if v[2] == "佃" {
				v[4] = "月曜日・木曜日"
			}
			if v[2] == "銀座" {
				v[4] = "火曜日・金曜日"
			}
		}
		return r
	})
	if _, err = s.Import(ctx, unrelated); err != nil {
		t.Fatal(err)
	}
	plans, err = schedules.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plans {
		if p.NeedsReview != (p.District == "佃") {
			t.Fatalf("unrelated change %+v", p)
		}
	}
	// Returning to the confirmed public weekdays removes the computed warning.
	if _, err = s.Import(ctx, raw); err != nil {
		t.Fatal(err)
	}
	plans, err = schedules.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plans {
		if p.NeedsReview {
			t.Fatal("review persisted after confirmed version restored")
		}
	}

	// Repeated reads have no import side effects.
	var before, after int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM import_runs").Scan(&before); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := s.Current(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM import_runs").Scan(&after); err != nil || before != after {
		t.Fatal("reads changed import history", err)
	}
}
