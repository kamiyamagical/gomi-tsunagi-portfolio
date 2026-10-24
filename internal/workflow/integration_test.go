package workflow

import (
	"context"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/calendar"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"gomi-support/internal/views"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMySQLWorkflow(t *testing.T) {
	addr := os.Getenv("TEST_MYSQL_ADDR")
	if addr == "" {
		t.Skip("make integration-test")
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
	ctx := context.Background()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_case_events", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets"} {
		if _, err = db.Exec("DELETE FROM " + table); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../../data/reference/chuo_gomitoshigen_20261011.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (calendar.Store{DB: db}).Import(ctx, raw); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC)
	plans := schedule.Store{DB: db}
	if err = plans.Seed(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err = plans.Generate(ctx, now); err != nil {
		t.Fatal(err)
	}
	s := Store{DB: db}
	vstore := views.Store{DB: db}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err = db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err = db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	visit := func(h int, date string) int64 {
		t.Helper()
		var id int64
		if err = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND visit_date=?", h, date).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	status := func(err error, want int) {
		t.Helper()
		var p *Problem
		if !errors.As(err, &p) || p.Status != want {
			t.Fatalf("want status %d got %v", want, err)
		}
	}
	exec("UPDATE accounts SET active=TRUE WHERE role='desk'")
	future := visit(1, "2026-10-26")
	in := SuspendInput{future, "resident", "", "phone", now}
	receipt, err := s.Suspend(ctx, 1, 1, "create-1", in, now)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Suspend(ctx, 1, 1, "create-1", in, now.Add(time.Minute))
	if err != nil || receipt != again {
		t.Fatalf("replay changed %+v %+v %v", receipt, again, err)
	}
	changed := in
	changed.RequesterName = "異なる内容"
	_, err = s.Suspend(ctx, 1, 1, "create-1", changed, now)
	status(err, 409)
	_, err = s.Suspend(ctx, 2, 1, "other-key", in, now)
	status(err, 409)
	_, err = s.Suspend(ctx, 1, 2, "create-1", in, now)
	status(err, 409)
	_, err = s.Suspend(ctx, 1, 1, "", in, now)
	status(err, 422)
	todayInput := in
	todayInput.VisitID = visit(1, "2026-10-19")
	_, err = s.Suspend(ctx, 1, 1, "today", todayInput, now)
	status(err, 422)
	if count("SELECT COUNT(*) FROM visits WHERE id=? AND schedule_status='scheduled'", future) != 1 {
		t.Fatal("pending changed schedule")
	}
	_, err = s.Decide(ctx, 1, receipt.ID, DecisionInput{Status: "applied", ExpectedVersion: 1}, now)
	status(err, 422)
	_, err = s.Decide(ctx, 1, receipt.ID, DecisionInput{Status: "applied", ExpectedVersion: 1, EvidenceType: "authorized_helper"}, now)
	status(err, 422)
	// Same-version apply/reject: exactly one success and one conflict.
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i, d := range []DecisionInput{{Status: "applied", ExpectedVersion: 1, EvidenceType: "resident_confirmed"}, {Status: "rejected", ExpectedVersion: 1, RejectionReason: "本人へ確認した結果"}} {
		wg.Add(1)
		go func(actor int64, d DecisionInput) {
			defer wg.Done()
			_, e := s.Decide(ctx, actor, receipt.ID, d, now)
			errs <- e
		}(int64(i+1), d)
	}
	wg.Wait()
	close(errs)
	success, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else {
			status(e, 409)
			conflicts++
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("decision race")
	}
	decision, err := s.Suspension(ctx, receipt.ID)
	if err != nil {
		t.Fatal(err)
	}
	notice := NoticeInput{Recipient: "本人", Method: "paper", Outcome: "delivered", DeliveryConfirmed: false, ContactedAt: now}
	_, err = s.Notice(ctx, 1, receipt.ID, "notice1", notice, now)
	status(err, 422)
	notice.DeliveryConfirmed = true
	notice.ContactedAt = now.Add(-time.Second)
	_, err = s.Notice(ctx, 1, receipt.ID, "notice1", notice, now)
	status(err, 422)
	notice.ContactedAt = now.Add(time.Second)
	_, err = s.Notice(ctx, 1, receipt.ID, "notice1", notice, now)
	status(err, 422)
	notice.ContactedAt = now
	n1, err := s.Notice(ctx, 1, receipt.ID, "notice1", notice, now)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := s.Notice(ctx, 1, receipt.ID, "notice1", notice, now.Add(time.Minute))
	if err != nil || n1 != n2 {
		t.Fatal("notice replay", err)
	}
	if count("SELECT COUNT(*) FROM notice_records WHERE suspension_id=?", receipt.ID) != 1 {
		t.Fatal("notice retry created duplicate records")
	}
	// Old undelivered rejection remains accessible after another pending request.
	second := visit(4, "2026-10-22")
	a, err := s.Suspend(ctx, 1, 4, "second", SuspendInput{second, "proxy", "架空代理", "phone", now}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Decide(ctx, 1, a.ID, DecisionInput{Status: "rejected", ExpectedVersion: 1, RejectionReason: "合意を確認できないため"}, now); err != nil {
		t.Fatal(err)
	}
	b, err := s.Suspend(ctx, 1, 4, "third", SuspendInput{second, "resident", "", "phone", now}, now)
	if err != nil {
		t.Fatal(err)
	}
	rawWaiting, err := vstore.Visits(ctx, "desk", 1, views.VisitFilter{Waiting: "undelivered"}, now.AddDate(0, 0, 14))
	if err != nil {
		t.Fatal(err)
	}
	waiting := rawWaiting.([]views.DeskVisit)
	found := false
	for _, v := range waiting {
		for _, id := range v.UndeliveredIDs {
			if id == a.ID {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("old undelivered lost")
	}
	_, err = s.Decide(ctx, 1, b.ID, DecisionInput{Status: "applied", ExpectedVersion: 1, EvidenceType: "resident_confirmed"}, now.AddDate(0, 0, 3))
	status(err, 422)
	if _, err = s.Decide(ctx, 1, b.ID, DecisionInput{Status: "rejected", ExpectedVersion: 1, RejectionReason: "対象日を迎えたため"}, now.AddDate(0, 0, 3)); err != nil {
		t.Fatal(err)
	}
	// Valid suspension then delayed actual visit: one case even with explicit request.
	target := visit(6, "2026-10-21")
	pa, err := s.Suspend(ctx, 1, 6, "pause-report", SuspendInput{target, "resident", "", "phone", now}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Decide(ctx, 1, pa.ID, DecisionInput{Status: "applied", ExpectedVersion: 1, EvidenceType: "resident_confirmed"}, now); err != nil {
		t.Fatal(err)
	}
	day := now.AddDate(0, 0, 2)
	yes, no := true, false
	report := ReportInput{Result: "collected", PerformedAt: &day, RequestFollowup: &yes}
	_, err = s.Report(ctx, 4, target, report, day)
	if err == nil {
		t.Fatal("other field reported")
	}
	if _, err = s.Report(ctx, 3, target, report, day); err != nil {
		t.Fatal(err)
	}
	if count("SELECT COUNT(*) FROM followup_cases WHERE visit_id=?", target) != 1 {
		t.Fatal("case count")
	}
	if _, err = s.Report(ctx, 3, target, report, day.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	different := report
	different.Note = "同日再訪問"
	_, err = s.Report(ctx, 3, target, different, day)
	status(err, 409)
	cases, err := s.Cases(ctx, "open")
	if err != nil || len(cases) != 1 {
		t.Fatal("case list", err)
	}
	caseID := cases[0].ID
	// Two visits in one household create independent cases.
	other := visit(6, "2026-10-24")
	otherDay := now.AddDate(0, 0, 5)
	if _, err = s.Report(ctx, 3, other, ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &otherDay, RequestFollowup: &yes}, otherDay); err != nil {
		t.Fatal(err)
	}
	cases, err = s.Cases(ctx, "open")
	if err != nil || len(cases) != 2 || len(cases[0].OtherOpenIDs) != 1 {
		t.Fatal("other open cases", err)
	}
	// Close concurrency and retry after close must not reopen a case.
	errs = make(chan error, 2)
	for i := 1; i <= 2; i++ {
		wg.Add(1)
		go func(actor int64) {
			defer wg.Done()
			_, e := s.Close(ctx, actor, caseID, "close-race", CloseInput{"closed", 1, "本人に確認し、次回は合意場所へ準備することを確認"}, otherDay)
			errs <- e
		}(int64(i))
	}
	wg.Wait()
	close(errs)
	success = 0
	for e := range errs {
		if e == nil {
			success++
		} else {
			status(e, 409)
		}
	}
	if success != 1 {
		t.Fatal("close race")
	}
	if _, err = s.Report(ctx, 3, target, report, otherDay); err != nil {
		t.Fatal(err)
	}
	if count("SELECT COUNT(*) FROM followup_cases WHERE id=? AND status='closed' AND closed_by IN (1,2)", caseID) != 1 {
		t.Fatal("reopened case")
	}
	// This workflow fixture explicitly authorizes household 6; demo seeds do not.
	exec("INSERT INTO household_access_grants(account_id,household_id,active,approved_at) VALUES(5,6,TRUE,?)", otherDay)
	portal, err := vstore.Portal(ctx, 5, 6, otherDay)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, v := range portal.Recent {
		if v.ID == target {
			found = v.Mismatch && v.Status == "suspended" && v.FollowupStatus != nil && *v.FollowupStatus == "closed"
		}
	}
	if !found {
		t.Fatal("public mismatch")
	}
	before := count("SELECT COUNT(*) FROM followup_cases WHERE status='open'")
	if _, err = plans.Generate(ctx, otherDay.AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	if before != count("SELECT COUNT(*) FROM followup_cases WHERE status='open'") {
		t.Fatal("generation closed cases")
	}
	// Inject a case insertion failure and verify the report and visit both roll back.
	bad := visit(2, "2026-10-20")
	badDay := now.AddDate(0, 0, 1)
	exec(fmt.Sprintf("ALTER TABLE followup_cases ADD CONSTRAINT workflow_fail CHECK (visit_id <> %d)", bad))
	if _, err = s.Report(ctx, 3, bad, ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &badDay, RequestFollowup: &yes}, badDay); err == nil {
		t.Fatal("injected failure ignored")
	}
	exec("ALTER TABLE followup_cases DROP CHECK workflow_fail")
	if count("SELECT COUNT(*) FROM visit_reports WHERE visit_id=?", bad) != 0 || count("SELECT COUNT(*) FROM visits WHERE id=? AND result IS NOT NULL", bad) != 0 {
		t.Fatal("report did not roll back")
	}
	// report_only does not require a case; suspended without report remains excluded from missing.
	normal := visit(1, "2026-10-19")
	if _, err = s.Report(ctx, 4, normal, ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &now, RequestFollowup: &no}, now); err != nil {
		t.Fatal(err)
	}
	if count("SELECT COUNT(*) FROM followup_cases WHERE visit_id=?", normal) != 0 {
		t.Fatal("unnecessary case")
	}
	_, err = s.Suspend(ctx, 1, 1, "reported", SuspendInput{normal, "resident", "", "phone", now}, now.AddDate(0, 0, -1))
	if err == nil {
		t.Fatal("reported visit accepted")
	}
	if decision.Status == "applied" {
		result, err := vstore.Visits(ctx, "desk", 1, views.VisitFilter{Date: "2026-10-26"}, now.AddDate(0, 0, 7))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range result.([]views.DeskVisit) {
			if v.ID == future && (v.Unreported || v.Result != nil) {
				t.Fatal("suspension created missing/report")
			}
		}
	}
}
