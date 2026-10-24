package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"gomi-support/internal/auth"
	"gomi-support/internal/calendar"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMySQLAuthorization(t *testing.T) {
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
	now := time.Date(2026, 10, 19, 1, 0, 0, 0, time.UTC)
	s := schedule.Store{DB: db}
	if err = s.Seed(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Generate(ctx, now); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.Hash("integration-password-123")
	if err != nil {
		t.Fatal(err)
	}
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec("UPDATE accounts SET active=TRUE,password_hash=?", hash)
	// Poison private fields to prove their values never leak to the other roles.
	mustExec("UPDATE households SET private_contact='PRIVATE_PHONE',work_notes='WORK_ONLY',room='ROOM_ONLY',building_address='BUILDING_ONLY',collection_point='POINT_ONLY',address_verified=TRUE")
	static := t.TempDir()
	if err = os.WriteFile(filepath.Join(static, "index.html"), []byte("<html>SPA</html>"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{DB: db, Origins: []string{"http://localhost:5173"}, StaticDir: static, Now: func() time.Time { return now }}
	h := New(calendar.Store{DB: db}, opts)
	req := func(method, path, body, token, csrf, origin string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: token})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("Idempotency-Key", "test-http-key")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if strings.HasPrefix(path, "/api/") && !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
			t.Fatal("API returned non JSON", path, w.Code, w.Body.String())
		}
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cache")
		}
	}
	login := func(name string) string {
		t.Helper()
		w := req("POST", "/api/v1/session", `{"login_name":"`+name+`","password":"integration-password-123"}`, "", "", "http://localhost:5173")
		expect(w, 200)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
			t.Fatal("cookie flags")
		}
		return cookies[0].Value
	}
	for _, path := range []string{"/api/v1/collection-rules", "/api/v1/households", "/api/v1/households/1", "/api/v1/visits?date=2026-10-19", "/api/v1/portal/households", "/api/v1/portal/households/1", "/api/v1/session"} {
		expect(req("GET", path, "", "", "", ""), 401)
	}
	expect(req("POST", "/api/v1/session", `{}`, "", "", "https://evil.example"), 403)
	expect(req("POST", "/api/v1/session", `{}`, "", "", ""), 403)
	expect(req("POST", "/api/v1/session", `{"login_name":"desk1","password":"wrong"}`, "", "", "http://localhost:5173"), 401)
	expect(req("POST", "/api/v1/session", `{"login_name":"none","password":"wrong"}`, "", "", "http://localhost:5173"), 401)
	expect(req("POST", "/api/v1/session", `{"extra":true}`, "", "", "http://localhost:5173"), 400)
	desk := login("desk1")
	field := login("field1")
	family := login("supporter1")
	for _, name := range []string{"desk2", "field2", "supporter2"} {
		_ = login(name)
	}
	var stored string
	if err = db.QueryRow("SELECT token_hash FROM sessions WHERE token_hash=?", auth.Digest(desk)).Scan(&stored); err != nil || stored == desk {
		t.Fatal("session hash storage", err)
	}
	for _, token := range []string{field, family} {
		expect(req("GET", "/api/v1/collection-rules", "", token, "", ""), 403)
		expect(req("GET", "/api/v1/households/1", "", token, "", ""), 403)
	}
	expect(req("GET", "/api/v1/portal/households", "", field, "", ""), 403)
	expect(req("GET", "/api/v1/visits?date=2026-10-19", "", family, "", ""), 403)
	expect(req("GET", "/api/v1/collection-rules", "", desk, "", ""), 200)
	expect(req("GET", "/api/v1/households/999", "", desk, "", ""), 404)
	expect(req("GET", "/api/v1/visits", "", field, "", ""), 422)
	expect(req("GET", "/api/v1/visits?date=2026-02-30", "", desk, "", ""), 422)
	mustExec("INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at) VALUES (6,6,'burnable','2026-10-19',3,?)", now)
	mustExec("UPDATE accounts SET display_name='担当表示テスト' WHERE id=3")
	for _, path := range []string{"/api/v1/households", "/api/v1/households/4", "/api/v1/visits?date=2026-10-19"} {
		res := req("GET", path, "", desk, "", "")
		expect(res, 200)
		if !strings.Contains(res.Body.String(), `"assigned_name":"担当表示テスト"`) {
			t.Fatalf("missing assigned display name: %s", path)
		}
	}
	monthRes := req("GET", "/api/v1/visits?month=2026-10", "", field, "", "")
	expect(monthRes, 200)
	var monthItems struct {
		Items []struct {
			ID   int64  `json:"id"`
			Date string `json:"visit_date"`
		} `json:"items"`
	}
	if err := json.Unmarshal(monthRes.Body.Bytes(), &monthItems); err != nil {
		t.Fatal(err)
	}
	if len(monthItems.Items) == 0 {
		t.Fatal("empty assigned calendar")
	}
	for _, v := range monthItems.Items {
		var owner int64
		if err := db.QueryRow("SELECT assigned_to FROM visits WHERE id=?", v.ID).Scan(&owner); err != nil {
			t.Fatal(err)
		}
		if owner != 3 || !strings.HasPrefix(v.Date, "2026-10-") {
			t.Fatal("calendar scope", v)
		}
	}
	expect(req("GET", "/api/v1/visits?month=2026-13", "", field, "", ""), 422)
	expect(req("GET", "/api/v1/visits?month=2026-10&date=2026-10-19", "", field, "", ""), 422)
	expect(req("GET", "/api/v1/visits?month=2026-10&household_id=2", "", field, "", ""), 403)
	expect(req("GET", "/api/v1/visits?month=2026-10", "", family, "", ""), 403)
	fieldRes := req("GET", "/api/v1/visits?date=2026-10-19", "", field, "", "")
	expect(fieldRes, 200)
	if !strings.Contains(fieldRes.Body.String(), schedule.InitialHouseholdNames[3]) || !strings.Contains(fieldRes.Body.String(), schedule.InitialHouseholdNames[5]) {
		t.Fatal("cross-district visits missing")
	}
	for _, key := range []string{"private_contact", "PRIVATE_PHONE", "contact_method", "assigned_to", "assigned_name"} {
		if strings.Contains(fieldRes.Body.String(), key) {
			t.Fatal("field leak", key)
		}
	}
	if !strings.Contains(fieldRes.Body.String(), "WORK_ONLY") {
		t.Fatal("missing work info")
	}
	if strings.Contains(fieldRes.Body.String(), "query=BUILDING_ONLY+ROOM_ONLY") {
		t.Fatal("room in map")
	}
	var other, own, unassigned int64
	for _, query := range []struct {
		sql  string
		dest *int64
	}{{"SELECT id FROM visits WHERE visit_date='2026-10-19' AND assigned_to=4 LIMIT 1", &other}, {"SELECT id FROM visits WHERE visit_date='2026-10-19' AND assigned_to=3 LIMIT 1", &own}, {"SELECT id FROM visits WHERE visit_date='2026-10-19' AND assigned_to IS NULL LIMIT 1", &unassigned}} {
		if err = db.QueryRow(query.sql).Scan(query.dest); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{other, unassigned} {
		expect(req("GET", fmtPath(id), "", field, "", ""), 404)
	}
	expect(req("GET", fmtPath(own), "", field, "", ""), 200)
	familyRes := req("GET", "/api/v1/portal/households/2", "", family, "", "")
	expect(familyRes, 200)
	for _, key := range []string{"private_contact", "PRIVATE_PHONE", "WORK_ONLY", "ROOM_ONLY", "BUILDING_ONLY", "POINT_ONLY", "building_address", "no_waste_action", "district", "map_url", "assigned_to", "assigned_name", "plans"} {
		if strings.Contains(familyRes.Body.String(), key) {
			t.Fatal("supporter leak", key)
		}
	}
	expect(req("GET", "/api/v1/portal/households/1", "", family, "", ""), 404)
	expect(req("GET", "/api/v1/portal/households/999", "", family, "", ""), 404)
	list := req("GET", "/api/v1/portal/households", "", family, "", "")
	expect(list, 200)
	if strings.Contains(list.Body.String(), schedule.InitialHouseholdNames[0]) {
		t.Fatal("ungranted household in list")
	}
	// Family demos have one explicitly linked household, not every even/odd ID.
	var familyList struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	if err = json.Unmarshal(list.Body.Bytes(), &familyList); err != nil || len(familyList.Items) != 1 || familyList.Items[0].ID != 2 {
		t.Fatal("family1 scope", list.Body.String(), err)
	}
	otherFamily := login("supporter2")
	otherList := req("GET", "/api/v1/portal/households", "", otherFamily, "", "")
	expect(otherList, 200)
	if err = json.Unmarshal(otherList.Body.Bytes(), &familyList); err != nil || len(familyList.Items) != 1 || familyList.Items[0].ID != 1 {
		t.Fatal("family2 scope", otherList.Body.String(), err)
	}
	expect(req("GET", "/api/v1/portal/households/2", "", otherFamily, "", ""), 404)
	expect(req("GET", "/api/v1/portal/households/4", "", family, "", ""), 404)
	// Repair a legacy overbroad grant without deleting its audit history.
	mustExec("INSERT INTO household_access_grants(account_id,household_id,active,approved_at) VALUES(5,4,TRUE,?)", now)
	expect(req("GET", "/api/v1/portal/households/4", "", family, "", ""), 200)
	if n, e := (schedule.Store{DB: db}).RestrictDemoFamilyAccess(ctx, now); e != nil || n != 1 {
		t.Fatal("repair grants", n, e)
	}
	expect(req("GET", "/api/v1/portal/households/4", "", family, "", ""), 404)
	var revoked bool
	if e := db.QueryRow("SELECT NOT active AND revoked_at IS NOT NULL FROM household_access_grants WHERE account_id=5 AND household_id=4").Scan(&revoked); e != nil || !revoked {
		t.Fatal("revocation history", e)
	}
	if e := (schedule.Store{DB: db}).Seed(ctx, now); e != nil {
		t.Fatal(e)
	}
	expect(req("GET", "/api/v1/portal/households/4", "", family, "", ""), 404)
	expect(req("GET", "/api/v1/portal/households/2", "", family, "", ""), 200)
	// Exercise mutation routes, CSRF and role boundaries through the HTTP handler.
	var upcoming int64
	if err = db.QueryRow("SELECT id FROM visits WHERE household_id=4 AND visit_date='2026-10-22'").Scan(&upcoming); err != nil {
		t.Fatal(err)
	}
	suspendBody := fmt.Sprintf(`{"visit_id":%d,"requester_type":"resident","requester_name":"","received_method":"phone","received_at":"2026-10-19T05:00:00+09:00"}`, upcoming)
	path := "/api/v1/households/4/suspensions"
	expect(req("POST", path, suspendBody, desk, "", "http://localhost:5173"), 403)
	expect(req("POST", path, suspendBody, family, auth.CSRF(family), "http://localhost:5173"), 403)
	created := req("POST", path, suspendBody, desk, auth.CSRF(desk), "http://localhost:5173")
	expect(created, 201)
	var saved struct {
		Data struct {
			ID int64 `json:"id"`
		}
	}
	if err = json.Unmarshal(created.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	retry := req("POST", path, suspendBody, desk, auth.CSRF(desk), "http://localhost:5173")
	expect(retry, 201)
	if retry.Body.String() != created.Body.String() {
		t.Fatal("HTTP idempotency response changed")
	}
	sp := fmt.Sprintf("/api/v1/suspensions/%d", saved.Data.ID)
	expect(req("GET", sp, "", field, "", ""), 403)
	expect(req("GET", sp, "", desk, "", ""), 200)
	expect(req("PATCH", sp, `{"status":"applied","expected_version":1,"evidence_type":"resident_confirmed"}`, desk, auth.CSRF(desk), "http://localhost:5173"), 200)
	expect(req("POST", sp+"/notices", `{"recipient":"本人","method":"phone","outcome":"delivered","delivery_confirmed":true,"contacted_at":"2026-10-19T01:00:00Z"}`, desk, auth.CSRF(desk), "http://localhost:5173"), 201)
	expect(req("GET", "/api/v1/visits?waiting=pending", "", field, "", ""), 403)
	expect(req("GET", "/api/v1/followup-cases", "", family, "", ""), 403)
	expect(req("PUT", fmt.Sprintf("/api/v1/visits/%d/report", own), `{}`, desk, auth.CSRF(desk), "http://localhost:5173"), 403)
	expect(req("PUT", fmt.Sprintf("/api/v1/visits/%d/report", own), `{}`, field, "", "http://localhost:5173"), 403)
	expect(req("PUT", fmt.Sprintf("/api/v1/visits/%d/report", own), `{"result":"collected","performed_at":"2026-10-19T00:30:00Z","reason":"","note":"","request_followup":false}`, field, auth.CSRF(field), "http://localhost:5173"), 200)
	expect(req("PATCH", "/api/v1/followup-cases/999", `{"status":"closed","expected_version":1,"resolution":"確認済み"}`, field, auth.CSRF(field), "http://localhost:5173"), 403)

	// Followup APIs retain the same role/scope boundary and hide internal work from other roles.
	mustExec("INSERT INTO followup_cases(visit_id,requested,schedule_report_mismatch,created_at) VALUES(?,TRUE,FALSE,?)", own, now)
	var caseID int64
	if err = db.QueryRow("SELECT id FROM followup_cases WHERE visit_id=?", own).Scan(&caseID); err != nil {
		t.Fatal(err)
	}
	cp := fmt.Sprintf("/api/v1/followup-cases/%d", caseID)
	for _, suffix := range []string{"", "/assignees"} {
		expect(req("GET", cp+suffix, "", field, "", ""), 403)
		expect(req("GET", cp+suffix, "", family, "", ""), 403)
		expect(req("GET", cp+suffix, "", desk, "", ""), 200)
	}
	claimBody := `{"expected_version":1,"next_action":"INTERNAL_ACTION","due_at":"2026-10-20T00:00:00Z"}`
	expect(req("POST", cp+"/claim", claimBody, desk, "", "http://localhost:5173"), 403)
	expect(req("POST", cp+"/claim", claimBody, desk, auth.CSRF(desk), "https://evil.example"), 403)
	noKey := httptest.NewRequest("POST", cp+"/claim", strings.NewReader(claimBody))
	noKey.AddCookie(&http.Cookie{Name: cookieName, Value: desk})
	noKey.Header.Set("Origin", "http://localhost:5173")
	noKey.Header.Set("Content-Type", "application/json")
	noKey.Header.Set("X-CSRF-Token", auth.CSRF(desk))
	noKeyResult := httptest.NewRecorder()
	h.ServeHTTP(noKeyResult, noKey)
	expect(noKeyResult, 422)
	expect(req("POST", cp+"/claim", claimBody, desk, auth.CSRF(desk), "http://localhost:5173"), 200)
	expect(req("POST", cp+"/claim", claimBody, desk, auth.CSRF(desk), "http://localhost:5173"), 200)
	caseDetail := req("GET", cp, "", desk, "", "")
	expect(caseDetail, 200)
	if !strings.Contains(caseDetail.Body.String(), "INTERNAL_ACTION") || !strings.Contains(caseDetail.Body.String(), "claimed") {
		t.Fatal("missing detail/history")
	}
	for _, view := range []struct{ path, token string }{{"/api/v1/visits?date=2026-10-19", field}, {"/api/v1/portal/households/2", family}} {
		res := req("GET", view.path, "", view.token, "", "")
		expect(res, 200)
		for _, key := range []string{"INTERNAL_ACTION", "owner_name", "next_action", "due_at", "handover_reason", "events"} {
			if strings.Contains(res.Body.String(), key) {
				t.Fatal("internal case leak", key)
			}
		}
	}
	mustExec("UPDATE account_municipalities SET active=FALSE WHERE account_id=1")
	for _, suffix := range []string{"", "/assignees"} {
		expect(req("GET", cp+suffix, "", desk, "", ""), 404)
	}
	expect(req("POST", cp+"/claim", claimBody, desk, auth.CSRF(desk), "http://localhost:5173"), 404)
	mustExec("UPDATE account_municipalities SET active=TRUE WHERE account_id=1")
	// Revocation and account state are checked on every read.
	mustExec("UPDATE household_access_grants SET active=FALSE,revoked_at=? WHERE account_id=5 AND household_id=2", now)
	expect(req("GET", "/api/v1/portal/households/2", "", family, "", ""), 404)
	mustExec("UPDATE accounts SET active=FALSE WHERE id=3")
	expect(req("GET", "/api/v1/visits?date=2026-10-19", "", field, "", ""), 401)
	mustExec("UPDATE accounts SET active=TRUE WHERE id=3")
	expect(req("DELETE", "/api/v1/session", "", desk, "", "http://localhost:5173"), 403)
	expect(req("DELETE", "/api/v1/session", "", desk, auth.CSRF(desk), "https://evil.example"), 403)
	expect(req("GET", "/api/v1/session", "", desk, "", ""), 200)
	expect(req("DELETE", "/api/v1/session", "", desk, auth.CSRF(desk), "http://localhost:5173"), 200)
	expect(req("GET", "/api/v1/session", "", desk, "", ""), 401)
	mustExec("UPDATE sessions SET expires_at=? WHERE token_hash=?", now, auth.Digest(field))
	expect(req("GET", "/api/v1/session", "", field, "", ""), 401)
	// Recent results sort by visit date, and today's completed/suspended visits are not next visits.
	mustExec("UPDATE household_access_grants SET active=TRUE,revoked_at=NULL WHERE account_id=5 AND household_id=2")
	mustExec("INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at,result,performed_at) VALUES (2,2,'burnable','2026-10-19',3,?,'collected',?)", now, now)
	mustExec("UPDATE visits SET schedule_status='suspended' WHERE household_id=2 AND visit_date='2026-10-20'")
	for i := 1; i <= 12; i++ {
		mustExec("INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at,result) VALUES (2,2,'burnable',?,3,?,'collected')", fmt.Sprintf("2026-10-%02d", i), now.Add(time.Duration(13-i)*time.Hour))
	}
	w := req("GET", "/api/v1/portal/households/2", "", family, "", "")
	expect(w, 200)
	var portal struct {
		Data struct {
			Calendar []struct {
				Date        string `json:"visit_date"`
				HouseholdID int64  `json:"household_id"`
			} `json:"calendar_visits"`
			Next struct {
				Date string `json:"visit_date"`
			} `json:"next_visit"`
			Recent []struct {
				Date string `json:"visit_date"`
			} `json:"recent"`
		}
	}
	if err = json.Unmarshal(w.Body.Bytes(), &portal); err != nil {
		t.Fatal(err)
	}
	if portal.Data.Next.Date != "2026-10-23" || len(portal.Data.Recent) != 10 || portal.Data.Recent[0].Date != "2026-10-19" || portal.Data.Recent[1].Date != "2026-10-12" {
		t.Fatal("portal selection", w.Body.String())
	}
	oldVisit, futureVisit := false, false
	for _, v := range portal.Data.Calendar {
		if v.HouseholdID != 2 {
			t.Fatal("calendar leaks another household")
		}
		oldVisit = oldVisit || v.Date == "2026-10-01"
		futureVisit = futureVisit || v.Date > portal.Data.Next.Date
	}
	if !oldVisit || !futureVisit {
		t.Fatal("calendar must include older history and visits beyond the next visit", w.Body.String())
	}
	expect(req("GET", "/api/v1/does-not-exist", "", "", "", ""), 404)
	spa := req("GET", "/desk", "", "", "", "")
	expect(spa, 200)
	if !strings.Contains(spa.Body.String(), "SPA") {
		t.Fatal("direct navigation")
	}
	// Secure flag for HTTPS deployments.
	opts.SecureCookie = true
	h = New(calendar.Store{DB: db}, opts)
	secure := req("POST", "/api/v1/session", `{"login_name":"desk1","password":"integration-password-123"}`, "", "", "http://localhost:5173")
	expect(secure, 200)
	if !secure.Result().Cookies()[0].Secure {
		t.Fatal("missing Secure")
	}

}

func fmtPath(id int64) string { return fmt.Sprintf("/api/v1/visits?date=2026-10-19&id=%d", id) }
