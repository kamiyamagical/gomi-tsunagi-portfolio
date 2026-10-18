package workflow

import (
	"testing"
	"time"
)

func TestReportRules(t *testing.T) {
	now := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC)
	yes, no := true, false
	at := now.Add(-time.Hour)
	tests := []struct {
		name           string
		in             ReportInput
		status, policy string
		ok             bool
	}{
		{"normal", ReportInput{Result: "collected", PerformedAt: &at, RequestFollowup: &no}, "scheduled", "report_only", true},
		{"no timestamp", ReportInput{Result: "collected", RequestFollowup: &no}, "scheduled", "report_only", false},
		{"no waste optional", ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &at, RequestFollowup: &no}, "scheduled", "report_only", true},
		{"no waste requires contact", ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &at, RequestFollowup: &no}, "scheduled", "contact_desk", false},
		{"no waste contact", ReportInput{Result: "no_waste", Reason: "not_present", PerformedAt: &at, RequestFollowup: &yes}, "scheduled", "contact_desk", true},
		{"unable", ReportInput{Result: "unable_to_collect", Reason: "hazard", Note: "確認をお願いします", PerformedAt: &at, RequestFollowup: &yes}, "scheduled", "report_only", true},
		{"unable blank", ReportInput{Result: "unable_to_collect", Reason: "hazard", Note: "　", PerformedAt: &at, RequestFollowup: &yes}, "scheduled", "report_only", false},
		{"unvisited suspended", ReportInput{Result: "not_visited", Reason: "suspension", RequestFollowup: &no}, "suspended", "report_only", true},
		{"unvisited false suspension", ReportInput{Result: "not_visited", Reason: "suspension", RequestFollowup: &no}, "scheduled", "report_only", false},
		{"unvisited route", ReportInput{Result: "not_visited", Reason: "route", Note: "通行止め", RequestFollowup: &yes}, "scheduled", "report_only", true},
		{"unvisited timestamp", ReportInput{Result: "not_visited", Reason: "route", Note: "通行止め", RequestFollowup: &yes, PerformedAt: &at}, "scheduled", "report_only", false},
		{"missing boolean", ReportInput{Result: "collected", PerformedAt: &at}, "scheduled", "report_only", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateReport(tc.in, "2026-10-19", tc.status, tc.policy, now)
			if (err == nil) != tc.ok {
				t.Fatalf("got %v", err)
			}
		})
	}
	tomorrow := now.Add(24 * time.Hour)
	if ValidateReport(ReportInput{Result: "collected", PerformedAt: &tomorrow, RequestFollowup: &no}, "2026-10-20", "scheduled", "report_only", now) == nil {
		t.Fatal("future allowed")
	}
	yesterday := now.Add(-24 * time.Hour)
	if ValidateReport(ReportInput{Result: "collected", PerformedAt: &yesterday, RequestFollowup: &no}, "2026-10-19", "scheduled", "report_only", now) == nil {
		t.Fatal("wrong day allowed")
	}
}
