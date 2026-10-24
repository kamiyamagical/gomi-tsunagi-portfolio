package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/access"
	"gomi-support/internal/calendar"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMySQLFollowupOwnership(t *testing.T) {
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
	db, e := database.Open(cfg.FormatDSN())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); must(e) }
	must(database.Migrate(ctx, db))
	for _, table := range []string{"followup_case_events", "plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets"} {
		exec("DELETE FROM " + table)
	}
	raw, e := os.ReadFile("../../data/reference/chuo_gomitoshigen_20261011.csv")
	must(e)
	_, e = (calendar.Store{DB: db}).Import(ctx, raw)
	must(e)
	now := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC)
	plans := schedule.Store{DB: db}
	must(plans.Seed(ctx, now))
	_, e = plans.Generate(ctx, now)
	must(e)
	exec("UPDATE accounts SET active=TRUE")
	exec("INSERT INTO accounts(id,login_name,display_name,role,active) VALUES(99,'other','別自治体','desk',TRUE)")
	exec("INSERT INTO account_municipalities(account_id,municipality_code) VALUES(99,'13101')")
	s := Store{DB: db}
	a := access.With(ctx, 1, "desk")
	b := access.With(ctx, 2, "desk")
	due := now.Add(time.Hour)
	status := func(e error, want int) {
		t.Helper()
		var p *Problem
		if !errors.As(e, &p) || p.Status != want {
			t.Fatalf("want %d got %v", want, e)
		}
	}
	detail := func(id int64) Case { t.Helper(); c, e := s.CaseDetail(a, id, now); must(e); return c }
	newCase := func(h int) int64 {
		t.Helper()
		var visit, field int64
		var date time.Time
		must(db.QueryRow("SELECT id,assigned_to,visit_date FROM visits WHERE household_id=? AND result IS NULL ORDER BY visit_date,id LIMIT 1", h).Scan(&visit, &field, &date))
		yes := true
		performed := date.Add(5 * time.Hour)
		_, e := s.Report(ctx, field, visit, ReportInput{"no_waste", &performed, "not_present", "元の現場記録", &yes}, performed)
		must(e)
		var id int64
		must(db.QueryRow("SELECT id FROM followup_cases WHERE visit_id=?", visit).Scan(&id))
		_, e = s.Report(ctx, field, visit, ReportInput{"no_waste", &performed, "not_present", "元の現場記録", &yes}, performed)
		must(e)
		c := detail(id)
		if len(c.Events) != 1 || c.OwnerID != nil {
			t.Fatal("起票/報告再送", c)
		}
		return id
	}
	id := newCase(1)
	claim := ClaimInput{1, "本人へ電話", due}
	r, e := s.Claim(a, 1, id, "claim", claim, now)
	must(e)
	r2, e := s.Claim(a, 1, id, "claim", claim, now.Add(time.Minute))
	must(e)
	if r != r2 {
		t.Fatal("再送receipt changed")
	}
	_, e = s.Claim(b, 2, id, "second", claim, now)
	status(e, 409)
	_, e = s.Progress(b, 2, id, "wrong-owner", ProgressInput{2, "経過", "再連絡", due, ""}, now)
	status(e, 403)
	_, e = s.Progress(a, 1, id, "extend-invalid", ProgressInput{2, "不通", "再連絡", due.Add(time.Hour), ""}, now)
	status(e, 422)
	_, e = s.Progress(a, 1, id, "overdue", ProgressInput{2, "不通", "午後再連絡", due, ""}, due.Add(time.Minute))
	must(e)
	items, counts, e := s.CaseList(a, "open", "overdue", due.Add(time.Minute))
	must(e)
	if len(items) != 1 || counts["overdue"] != 1 {
		t.Fatal("超過が消えた")
	}
	_, e = s.Handover(a, 1, id, "handover", HandoverInput{3, 2, "午後の再連絡をお願いします"}, now)
	must(e)
	c := detail(id)
	if *c.OwnerID != 1 || *c.HandoverTo != 2 {
		t.Fatal("依頼時に担当が変わった")
	}
	_, e = s.Close(a, 1, id, "pending-close", CloseInput{"closed", 4, "確認済"}, now)
	status(e, 409)
	_, e = s.Progress(a, 1, id, "pending-progress", ProgressInput{4, "追加情報", "午後再連絡", due, ""}, now)
	must(e)
	_, e = s.HandoverDecision(b, 2, id, "old-accept", HandoverDecisionInput{ExpectedVersion: 4, Decision: "accept", NextAction: "午後再連絡", DueAt: due}, now)
	status(e, 409)
	_, e = s.HandoverDecision(b, 2, id, "accept", HandoverDecisionInput{ExpectedVersion: 5, Decision: "accept", NextAction: "午後再連絡", DueAt: due}, due.Add(time.Minute))
	must(e)
	r2, e = s.Claim(a, 1, id, "claim", claim, now)
	must(e)
	if r2 != r {
		t.Fatal("担当交代後の再送")
	}
	_, e = s.Progress(a, 1, id, "old-owner", ProgressInput{6, "経過", "電話", due, ""}, now)
	status(e, 403)
	_, e = s.Close(b, 2, id, "close", CloseInput{"closed", 6, "本人に確認済み。次回準備の合意を確認"}, now)
	must(e)
	c = detail(id)
	if c.Status != "closed" || *c.OwnerID != 2 || c.Result != "no_waste" || c.Note != "元の現場記録" || len(c.Events) != 7 {
		t.Fatalf("final %+v", c)
	}
	// Each event contains only approved state keys, not household contact data.
	for _, ev := range c.Events {
		var state map[string]any
		must(json.Unmarshal(ev.After, &state))
		if _, ok := state["household_id"]; ok {
			t.Fatal("audit leak")
		}
	}
	_, e = s.Close(b, 2, id, "close", CloseInput{"closed", 6, "別の結果"}, now)
	status(e, 409)
	// Invalid handover targets and scoped reads.
	id2 := newCase(2)
	_, e = s.Claim(a, 1, id2, "claim", claim, now)
	must(e)
	for _, target := range []int64{1, 3, 5, 99, 999} {
		_, e = s.Handover(a, 1, id2, fmt.Sprint(target), HandoverInput{2, target, "引継ぎ"}, now)
		status(e, 422)
	}
	other := access.With(ctx, 99, "desk")
	_, e = s.CaseDetail(other, id2, now)
	if !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("scope detail", e)
	}
	_, e = s.CaseAssignees(other, id2)
	if !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("scope candidates", e)
	}
	// Decline/cancel preserve owner and deadline; inactive recipient cannot accept.
	_, e = s.Handover(a, 1, id2, "h1", HandoverInput{2, 2, "引継ぎ"}, now)
	must(e)
	exec("UPDATE account_municipalities SET active=FALSE WHERE account_id=2")
	_, e = s.HandoverDecision(b, 2, id2, "invalidaccept", HandoverDecisionInput{ExpectedVersion: 3, Decision: "accept", NextAction: "電話", DueAt: due}, now)
	if !errors.Is(e, sql.ErrNoRows) {
		t.Fatal(e)
	}
	exec("UPDATE account_municipalities SET active=TRUE WHERE account_id=2")
	_, e = s.HandoverDecision(b, 2, id2, "decline", HandoverDecisionInput{ExpectedVersion: 3, Decision: "decline", Reason: "他対応のため"}, now)
	must(e)
	_, e = s.Handover(a, 1, id2, "h2", HandoverInput{4, 2, "再依頼"}, now)
	must(e)
	_, e = s.HandoverDecision(a, 1, id2, "cancel", HandoverDecisionInput{ExpectedVersion: 5, Decision: "cancel", Reason: "こちらで継続"}, now)
	must(e)
	_, e = s.Handover(a, 1, id2, "h3", HandoverInput{6, 2, "交代"}, now)
	must(e)
	exec("UPDATE accounts SET active=FALSE WHERE id=1")
	_, e = s.Claim(a, 1, id2, "claim", claim, now)
	if !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("inactive replay", e)
	}
	items, _, e = s.CaseList(b, "open", "needs_reassignment", now)
	must(e)
	if len(items) != 1 {
		t.Fatal("inactive owner")
	}
	_, e = s.Takeover(b, 2, id2, "takeover", TakeoverInput{7, "担当欠勤を職場で確認", "電話", due, ""}, now)
	must(e)
	exec("UPDATE accounts SET active=TRUE WHERE id=1")
	c = detail(id2)
	if *c.OwnerID != 2 || c.HandoverTo != nil || c.Events[len(c.Events)-1].EventType != "taken_over" {
		t.Fatal("takeover")
	}
	// Failure during event insertion rolls back case and receipt.
	id3 := newCase(3)
	exec(fmt.Sprintf("ALTER TABLE followup_case_events ADD CONSTRAINT followup_test_fail CHECK (case_id <> %d OR event_type <> 'claimed')", id3))
	_, e = s.Claim(a, 1, id3, "rollback", claim, now)
	if e == nil {
		t.Fatal("expected error")
	}
	exec("ALTER TABLE followup_case_events DROP CHECK followup_test_fail")
	if detail(id3).Version != 1 {
		t.Fatal("partial update")
	}
	_, e = s.Claim(a, 1, id3, "rollback", claim, now)
	must(e)
	// Competing first claims and competing accept/cancel use a single version.
	race := newCase(4)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, actor := range []int64{1, 2} {
		wg.Add(1)
		go func(actor int64) {
			defer wg.Done()
			_, e := s.Claim(access.With(ctx, actor, "desk"), actor, race, "race", claim, now)
			errs <- e
		}(actor)
	}
	wg.Wait()
	close(errs)
	wins := 0
	for e := range errs {
		if e == nil {
			wins++
		} else {
			status(e, 409)
		}
	}
	if wins != 1 || len(detail(race).Events) != 2 {
		t.Fatal("race")
	}
	c = detail(race)
	owner := *c.OwnerID
	target := int64(3) - owner
	ownerctx := access.With(ctx, owner, "desk")
	targetctx := access.With(ctx, target, "desk")
	_, e = s.Handover(ownerctx, owner, race, "race-h", HandoverInput{2, target, "交代"}, now)
	must(e)
	errs = make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, e := s.HandoverDecision(targetctx, target, race, "race-accept", HandoverDecisionInput{ExpectedVersion: 3, Decision: "accept", NextAction: "電話", DueAt: due}, now)
		errs <- e
	}()
	go func() {
		defer wg.Done()
		_, e := s.HandoverDecision(ownerctx, owner, race, "race-cancel", HandoverDecisionInput{ExpectedVersion: 3, Decision: "cancel", Reason: "取消"}, now)
		errs <- e
	}()
	wg.Wait()
	close(errs)
	wins = 0
	for e := range errs {
		if e == nil {
			wins++
		} else {
			status(e, 409)
		}
	}
	if wins != 1 || detail(race).HandoverTo != nil {
		t.Fatal("decision race")
	}
	immediate := newCase(5)
	_, e = s.Close(a, 1, immediate, "immediate", CloseInput{"closed", 1, "残対応なし"}, now)
	must(e)
	c = detail(immediate)
	if c.DueAt != nil || c.NextAction != "" || *c.OwnerID != 1 || len(c.Events) != 2 {
		t.Fatal("implicit claim")
	}
	// Replaying migration DDL after an interrupted receipt preserves data and FKs.
	exec("ALTER TABLE followup_cases DROP INDEX idx_case_due")
	exec("ALTER TABLE followup_cases DROP FOREIGN KEY fk_case_requester")
	exec("DELETE FROM schema_migrations WHERE version='008_followup_ownership.sql'")
	must(database.Migrate(ctx, db))
	if detail(immediate).Resolution != "残対応なし" {
		t.Fatal("migration destroyed data")
	}
}
func TestFollowupDue(t *testing.T) {
	now := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	c := CaseState{DueAt: &past}
	if e := actionDue(&c, "再連絡", past, "", now); e != nil {
		t.Fatal(e)
	}
	if e := actionDue(&c, "再連絡", now.Add(time.Hour), "", now); e == nil {
		t.Fatal("missing reason")
	}
	if e := actionDue(&c, "再連絡", now.Add(time.Hour), "本人の都合", now); e != nil {
		t.Fatal(e)
	}
	if e := actionDue(&c, "  ", now.Add(time.Hour), "", now); e == nil {
		t.Fatal("blank action")
	}
}
