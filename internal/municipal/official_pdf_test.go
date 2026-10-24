package municipal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewedChiyodaCalendars(t *testing.T) {
	paths, err := filepath.Glob("../../data/reference/municipal/chiyoda/*.json")
	if err != nil || len(paths) != 7 {
		t.Fatalf("reviewed calendars = %d, err=%v", len(paths), err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var d Document
		if err = json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		if err = d.Validate(); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if d.SourceRows != 365 || len(d.Rules) != 5 || d.ValidFrom != "2026-04-01" || d.ValidUntil != "2027-04-01" {
			t.Fatalf("unexpected coverage: %s", path)
		}
		for _, r := range d.Rules {
			if r.Schedule.Kind != "dates" || !r.RequiresConfirmation {
				t.Fatalf("calendar must preserve dates and geographic confirmation: %s", path)
			}
			for _, day := range r.Schedule.Dates {
				if day < d.ValidFrom || day >= d.ValidUntil {
					t.Fatalf("out-of-period date: %s", day)
				}
			}
			for _, day := range []string{"2026-12-31", "2027-01-01", "2027-01-02"} {
				for _, actual := range r.Schedule.Dates {
					if actual == day {
						t.Fatalf("original calendar marks holiday %s: %s", day, path)
					}
				}
			}
		}
		if d.SourceID == "chiyoda-ref-d8ef9ee3cc67" {
			r, _ := d.Find("calendar-1", "nonburnable")
			for day, want := range map[string]bool{"2027-01-04": true, "2027-01-18": true, "2027-01-11": false, "2026-06-29": false} {
				found := false
				for _, actual := range r.Schedule.Dates {
					if actual == day {
						found = true
					}
				}
				if found != want {
					t.Fatalf("original monthly/holiday date %s: %v", day, found)
				}
			}
			r, _ = d.Find("calendar-1", "plastic")
			found := false
			for _, day := range r.Schedule.Dates {
				if day == "2026-04-29" {
					found = true
				}
			}
			if !found {
				t.Fatal("national holiday must not remove a source-listed collection")
			}
		}
	}
}
