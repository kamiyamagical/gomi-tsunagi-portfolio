package workflow

import (
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"gomi-support/internal/access"
	"gomi-support/internal/schedule"
	"gomi-support/internal/views"
)

func TestMySQLReadOptimization(t *testing.T) {
	db, ctx, now, seed := readTestFixture(t)
	seed(10)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); must(e) }
	s := Store{DB: db}
	plans := schedule.Store{DB: db}
	// Two cases for one household, another municipality, and an unavailable handover target.
	exec("UPDATE visits SET household_id=1,visit_date='2026-10-25' WHERE id=2")
	exec("UPDATE households SET municipality_code='13101' WHERE id=10")
	exec("INSERT INTO accounts(id,login_name,display_name,role,active) VALUES(2,'read-target','架空引継ぎ先','desk',TRUE)")
	exec("INSERT INTO account_municipalities(account_id,municipality_code,active) VALUES(2,'13102',FALSE)")
	exec("UPDATE followup_cases SET handover_to=2 WHERE id=1")
	all, counts, e := s.CaseList(ctx, "open", "all", now)
	must(e)
	if len(all) != 9 || counts["overdue"] != 9 {
		t.Fatalf("scope/counts: %d %v", len(all), counts)
	}
	detail, e := s.CaseDetail(ctx, 1, now)
	must(e)
	if !reflect.DeepEqual(detail.OtherOpenIDs, []int64{2}) || detail.HandoverTargetAvailable || !detail.OwnerAvailable {
		t.Fatalf("detail: %+v", detail)
	}
	detail.Events = nil
	if !reflect.DeepEqual(all[0], detail) {
		t.Fatal("list/detail disagree")
	}
	_, e = s.CaseDetail(ctx, 10, now)
	if !errors.Is(e, sql.ErrNoRows) {
		t.Fatalf("out-of-scope detail: %v", e)
	}
	empty, e := plans.HouseholdPlans(ctx, 10)
	must(e)
	if len(empty) != 0 {
		t.Fatal("plan scope leaked")
	}
	empty, e = plans.HouseholdPlans(ctx, 99999)
	must(e)
	if empty == nil || len(empty) != 0 {
		t.Fatal("empty array contract")
	}
	noScope := access.With(ctx, 99999, "desk")
	none, _, e := s.CaseList(noScope, "open", "all", now)
	must(e)
	if none == nil || len(none) != 0 {
		t.Fatal("case empty array contract")
	}
	exec("UPDATE accounts SET active=FALSE WHERE id=1")
	reassigned, _, e := s.CaseList(ctx, "open", "needs_reassignment", now)
	must(e)
	if len(reassigned) != 9 {
		t.Fatal("inactive owner availability")
	}
	exec("UPDATE accounts SET active=TRUE WHERE id=1")
	// Establish a read snapshot, commit elsewhere, and verify old/new views explicitly.
	db.SetMaxOpenConns(2)
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	must(e)
	defer tx.Rollback()
	before, e := s.readCases(ctx, tx, now, 0)
	must(e)
	exec("UPDATE followup_cases SET status='closed',resolution='確認済み' WHERE id=2")
	exec("UPDATE account_municipalities SET active=TRUE WHERE account_id=2")
	during, e := s.readCases(ctx, tx, now, 0)
	must(e)
	if !reflect.DeepEqual(before, during) {
		t.Fatal("mixed read snapshot")
	}
	must(tx.Commit())
	after, e := s.CaseDetail(ctx, 1, now)
	must(e)
	if len(after.OtherOpenIDs) != 0 || !after.HandoverTargetAvailable {
		t.Fatal("next read did not refresh")
	}
	// Repeated calls must see new source state; document caching never crosses requests.
	first, e := plans.HouseholdPlans(ctx, 1)
	must(e)
	if len(first) != 1 || first[0].NeedsReview {
		t.Fatal("initial source")
	}
	exec("UPDATE municipal_sources SET review_required=TRUE WHERE id='bench'")
	second, e := plans.HouseholdPlans(ctx, 1)
	must(e)
	if !second[0].NeedsReview || second[0].PublicStatus != "review_required" {
		t.Fatal("stale source cache")
	}
	exec("UPDATE municipal_sources SET review_required=FALSE WHERE id='bench'")
	var raw string
	must(db.QueryRow("SELECT document FROM municipal_datasets WHERE id=1").Scan(&raw))
	var doc map[string]any
	must(json.Unmarshal([]byte(raw), &doc))
	doc["period_status"] = "not_stated"
	doc["valid_from"] = ""
	doc["valid_until_exclusive"] = ""
	changed, e := json.Marshal(doc)
	must(e)
	exec("UPDATE municipal_datasets SET document=? WHERE id=1", string(changed))
	third, e := plans.HouseholdPlans(ctx, 1)
	must(e)
	if !third[0].NeedsReview || third[0].PublicStatus != "period_unknown" {
		t.Fatal("document cache crossed calls")
	}
	// A corrupt unrelated plan must not prevent reading this household.
	exec("UPDATE support_plans SET recurrence=JSON_OBJECT('kind',JSON_ARRAY(1)) WHERE id=2")
	h, e := (views.Store{DB: db}).Household(ctx, 1)
	must(e)
	if len(h.Plans) != 1 {
		t.Fatal("unrelated plan included")
	}
}
