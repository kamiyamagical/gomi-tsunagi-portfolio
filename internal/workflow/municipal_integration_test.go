package workflow

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/access"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
	"gomi-support/internal/views"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestMySQLMunicipalManagement(t *testing.T) {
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
	if e = database.Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.ExecContext(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	for _, table := range []string{"plan_revisions", "account_municipalities", "idempotency_records", "notice_records", "suspensions", "followup_case_events", "followup_cases", "visit_reports", "sessions", "job_runs", "visits", "household_access_grants", "support_plans", "households", "accounts", "import_runs", "collection_rules", "calendar_datasets", "municipal_fetch_runs", "municipal_datasets", "municipal_sources"} {
		exec("DELETE FROM " + table)
	}
	for i, role := range []string{"desk", "field", "supporter", "desk"} {
		exec("INSERT INTO accounts(id,login_name,display_name,role,active) VALUES(?,?,?,?,TRUE)", 900+i, fmt.Sprintf("municipal%d", i), "架空担当", role)
	}
	for _, m := range municipal.Registry() {
		for _, actor := range []int{900, 901} {
			exec("INSERT INTO account_municipalities(account_id,municipality_code) VALUES(?,?)", actor, m.Code)
		}
	}
	exec("INSERT INTO account_municipalities(account_id,municipality_code) VALUES(903,'13102')")
	desk := access.With(ctx, 900, "desk")
	field := access.With(ctx, 901, "field")
	supporter := access.With(ctx, 902, "supporter")
	other := access.With(ctx, 903, "desk")
	s := Store{DB: db}
	vstore := views.Store{DB: db}
	now := time.Date(2026, 10, 24, 9, 0, 0, 0, municipal.Tokyo)
	created := now.AddDate(0, 0, -3)
	flag := false
	var firstHouse int64
	for _, m := range municipal.Registry() {
		t.Run(m.Code, func(t *testing.T) {
			for n := 0; n < 2; n++ {
				input := HouseholdInput{MunicipalityCode: m.Code, Label: fmt.Sprintf("架空%s世帯%d", m.Name, n), District: "実証用地域（公式日程ではない）", BuildingAddress: "実在しないテスト住所", CollectionPoint: "合意した玄関前", ContactMethod: "phone", PrivateContact: "架空連絡先", NoWasteAction: "report_only", EligibilityConfirmed: true}
				receipt, e := s.SaveHousehold(desk, 900, 0, fmt.Sprintf("h-%s-%d", m.Code, n), input, created)
				if e != nil {
					t.Fatal(e)
				}
				h := receipt.ID
				if firstHouse == 0 {
					firstHouse = h
				}
				repeated, e := s.SaveHousehold(desk, 900, 0, fmt.Sprintf("h-%s-%d", m.Code, n), input, created)
				if e != nil || repeated.ID != h {
					t.Fatal("household replay", repeated, e)
				}
				exec("INSERT INTO household_access_grants(account_id,household_id,active,approved_at) VALUES(902,?,TRUE,?)", h, created.UTC())
				pi := PlanInput{HouseholdID: h, WasteType: "burnable", CategoryLabel: "架空の可燃ごみ支援", AreaKey: "test-area", Recurrence: municipal.Recurrence{Kind: "weekly", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}}, ValidFrom: created.AddDate(0, 0, 1).Format(time.DateOnly), ValidUntil: now.AddDate(0, 1, 0).Format(time.DateOnly), AssignedTo: 901, AgreementNote: "架空の合意。公式日程の検証とは別。", AreaEvidence: "自動試験用の架空確認", AreaCheckedOn: created.Format(time.DateOnly)}
				preview, e := s.PreviewPlan(desk, 900, 0, pi, created)
				if e != nil {
					t.Fatal(e)
				}
				pi.PreviewToken = preview.Token
				p, e := s.SavePlan(desk, 900, 0, fmt.Sprintf("p-%s-%d", m.Code, n), pi, created)
				if e != nil {
					t.Fatal(e)
				}
				p2, e := s.SavePlan(desk, 900, 0, fmt.Sprintf("p-%s-%d", m.Code, n), pi, created)
				if e != nil || p.ID != p2.ID {
					t.Fatal("plan replay", e)
				}
				var visit, tomorrow int64
				if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND visit_date=?", h, now.Format(time.DateOnly)).Scan(&visit); e != nil {
					t.Fatal(e)
				}
				if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND visit_date=?", h, now.AddDate(0, 0, 1).Format(time.DateOnly)).Scan(&tomorrow); e != nil {
					t.Fatal(e)
				}
				if _, e = s.Report(field, 901, visit, ReportInput{Result: "collected", PerformedAt: &now, RequestFollowup: &flag}, now); e != nil {
					t.Fatal(e)
				}
				suspension, e := s.Suspend(desk, 900, h, fmt.Sprintf("s-%s-%d", m.Code, n), SuspendInput{VisitID: tomorrow, RequesterType: "resident", ReceivedMethod: "phone", ReceivedAt: now}, now)
				if e != nil {
					t.Fatal(e)
				}
				_, e = s.Decide(desk, 900, suspension.ID, DecisionInput{Status: "applied", ExpectedVersion: 1, EvidenceType: "resident_confirmed", EvidenceNote: "架空の本人確認"}, now)
				if e != nil {
					t.Fatal(e)
				}
				portal, e := vstore.Portal(supporter, 902, h, now)
				if e != nil || len(portal.Recent) == 0 || len(portal.Suspended) != 1 {
					t.Fatal("portal", portal, e)
				}
				if m.Code != "13102" {
					if _, e = vstore.Household(other, h); !errors.Is(e, sql.ErrNoRows) {
						t.Fatal("cross ward household", e)
					}
					if _, e = s.Suspend(other, 903, h, "forbidden", SuspendInput{VisitID: tomorrow}, now); !errors.Is(e, sql.ErrNoRows) {
						t.Fatal("cross ward write", e)
					}
				}
				// A recurring change must refuse the pending/applied suspension, without losing its visit ID.
				pi.ValidFrom = now.AddDate(0, 0, 1).Format(time.DateOnly)
				pi.ExpectedVersion = 1
				pi.Recurrence = municipal.Recurrence{Kind: "dates", Dates: []string{now.AddDate(0, 0, 3).Format(time.DateOnly)}}
				pi.PreviewToken = ""
				change, e := s.PreviewPlan(desk, 900, p.ID, pi, now)
				if e != nil || len(change.Blocked) == 0 {
					t.Fatal("expected related-record blocker", change, e)
				}
				pi.PreviewToken = change.Token
				if _, e = s.SavePlan(desk, 900, p.ID, fmt.Sprintf("change-%s-%d", m.Code, n), pi, now); e == nil {
					t.Fatal("changed protected visit")
				}
			}
		})
	}
	houses, e := vstore.Households(other, 903, false, "")
	if e != nil || len(houses) != 2 {
		t.Fatal("scoped list", len(houses), e)
	}
	plans, e := (schedule.Store{DB: db}).Plans(other)
	if e != nil || len(plans) != 2 {
		t.Fatal("scoped plans", len(plans), e)
	}
	exec("UPDATE account_municipalities SET active=FALSE WHERE account_id=900 AND municipality_code='13101'")
	if _, e = vstore.Household(desk, firstHouse); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("revoked membership", e)
	}
	public := municipal.Store{DB: db}
	if e = public.Init(ctx); e != nil {
		t.Fatal(e)
	}
	snaps, e := public.Snapshots(ctx, now)
	if e != nil || len(snaps) != len(municipal.Sources()) {
		t.Fatal(len(snaps), e)
	}
	// Source approval does not change any agreed plan or existing visit.
	doc := municipal.Document{MunicipalityCode: "13101", SourceID: "chiyoda-schedule", SourceURL: "https://example.invalid/test-fixture", ParserVersion: "test1", License: "synthetic test only", LicenseURL: "https://example.invalid/license", ValidFrom: "2026-01-01", ValidUntil: "2027-01-01", CoverageNote: "synthetic fixture, not official", Rules: []municipal.Rule{{AreaKey: "a", AreaLabel: "架空", CategoryID: "burnable", CategoryLabel: "可燃", Schedule: municipal.Recurrence{Kind: "weekly", Weekdays: []int{1}}, Locator: "fixture", OriginalText: "synthetic"}}}
	dataset, e := public.Stage(ctx, []byte("synthetic"), doc, now)
	if e != nil {
		t.Fatal(e)
	}
	again, e := public.Stage(ctx, []byte("synthetic"), doc, now)
	if e != nil || again != dataset {
		t.Fatal("stage dedup", again, e)
	}
	if e = public.Approve(ctx, dataset, "test reviewer", now); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = db.QueryRow("SELECT COUNT(*) FROM support_plans").Scan(&count); e != nil || count != 46 {
		t.Fatal("plan count", count, e)
	}
	// Two categories on one day remain separate; successful edits retain matching IDs.
	h := houses[0].ID
	pi := PlanInput{HouseholdID: h, WasteType: "resources", CategoryLabel: "架空資源", AreaKey: "test-area", Recurrence: municipal.Recurrence{Kind: "dates", Dates: []string{today(now), today(now.AddDate(0, 0, 2)), today(now.AddDate(0, 0, 3))}}, ValidFrom: today(created.AddDate(0, 0, 1)), ValidUntil: today(now.AddDate(0, 1, 0)), AssignedTo: 901, AgreementNote: "架空合意", AreaEvidence: "架空確認", AreaCheckedOn: today(created)}
	preview, e := s.PreviewPlan(desk, 900, 0, pi, created)
	if e != nil {
		t.Fatal(e)
	}
	pi.PreviewToken = preview.Token
	p, e := s.SavePlan(desk, 900, 0, "second-category", pi, created)
	if e != nil {
		t.Fatal(e)
	}
	var keep, cancelled, resourceToday int64
	if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND waste_type='resources' AND visit_date=?", h, today(now.AddDate(0, 0, 3))).Scan(&keep); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND waste_type='resources' AND visit_date=?", h, today(now.AddDate(0, 0, 2))).Scan(&cancelled); e != nil {
		t.Fatal(e)
	}
	if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND waste_type='resources' AND visit_date=?", h, today(now)).Scan(&resourceToday); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Report(field, 901, resourceToday, ReportInput{Result: "collected", PerformedAt: &now, RequestFollowup: &flag}, now); e != nil {
		t.Fatal(e)
	}
	pi.ExpectedVersion = 1
	pi.ValidFrom = today(now.AddDate(0, 0, 1))
	pi.Recurrence.Dates = []string{today(now.AddDate(0, 0, 3)), today(now.AddDate(0, 0, 4))}
	pi.PreviewToken = ""
	preview, e = s.PreviewPlan(desk, 900, p.ID, pi, now)
	if e != nil || len(preview.Cancelled) != 1 || preview.Cancelled[0] != cancelled || len(preview.Blocked) != 0 {
		t.Fatal("change preview", preview, e)
	}
	pi.PreviewToken = preview.Token
	changed, e := s.SavePlan(desk, 900, p.ID, "successful-change", pi, now)
	if e != nil || changed.Version != 2 {
		t.Fatal(changed, e)
	}
	var status string
	var kept int64
	if e = db.QueryRow("SELECT schedule_status FROM visits WHERE id=?", cancelled).Scan(&status); e != nil || status != "cancelled" {
		t.Fatal("cancelled history", status, e)
	}
	if e = db.QueryRow("SELECT id FROM visits WHERE household_id=? AND waste_type='resources' AND visit_date=?", h, today(now.AddDate(0, 0, 3))).Scan(&kept); e != nil || kept != keep {
		t.Fatal("ID preserved", kept, e)
	}
	if _, e = s.SavePlan(desk, 900, p.ID, "stale-change", pi, now); e == nil {
		t.Fatal("accepted stale plan version")
	}
	if e = db.QueryRow("SELECT COUNT(*) FROM visit_reports r JOIN visits v ON v.id=r.visit_id WHERE v.household_id=? AND v.visit_date=?", h, today(now)).Scan(&count); e != nil || count != 2 {
		t.Fatal("independent category reports", count, e)
	}

}

// A failed ward must not prevent another source from staging. Byte-only changes
// may advance reviewed semantics; structure changes and stale approvals may not.
func TestMySQLMunicipalRefresh(t *testing.T) {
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
	defer db.Close()
	ctx := context.Background()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	s := municipal.Store{DB: db}
	now := time.Now()
	chuo, _ := municipal.Lookup("13102")
	bunkyo, _ := municipal.Lookup("13105")
	raw, err := os.ReadFile("../../data/reference/municipal/13102-20261024.csv")
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() == bunkyo.FetchURL {
			return nil, errors.New("source offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw)), Header: make(http.Header)}, nil
	})}
	if err = s.RefreshSources(ctx, now, client, []municipal.Municipality{bunkyo, chuo}); err == nil {
		t.Fatal("fetch failure hidden")
	}
	var id int64
	if err = db.QueryRow("SELECT MAX(id) FROM municipal_datasets WHERE source_id=?", chuo.SourceID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err = s.Approve(ctx, id, "integration reviewer", now); err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err = s.RefreshSources(ctx, now.Add(time.Hour), client, []municipal.Municipality{chuo}); err != nil {
		t.Fatal(err)
	}
	snaps, err := s.Snapshots(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range snaps {
		if x.SourceID == chuo.SourceID && (x.ParseStatus != "unchanged" || x.Status != "period_unknown" || x.PendingCount != 0) {
			t.Fatalf("equivalent content: %+v", x)
		}
	}
	raw = []byte("unexpected,columns\n1,2\n")
	if err = s.RefreshSources(ctx, now.Add(2*time.Hour), client, []municipal.Municipality{chuo}); err == nil {
		t.Fatal("schema change accepted")
	}
	if err = s.Approve(ctx, id, "integration reviewer", now); err == nil {
		t.Fatal("stale original approved")
	}
	snaps, err = s.Snapshots(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range snaps {
		if x.SourceID == chuo.SourceID && (x.Status != "review_required" || x.ParseStatus != "failed") {
			t.Fatalf("schema change: %+v", x)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
