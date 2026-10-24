package municipal

import (
	"reflect"
	"testing"
)

func TestRecurrences(t *testing.T) {
	tests := []struct {
		name     string
		r        Recurrence
		from, to string
		want     []string
	}{
		{"fifth excluded", Recurrence{Kind: "monthly", Weekdays: []int{1}, Ordinals: []int{1, 3}}, "2026-03-01", "2026-04-01", []string{"2026-03-02", "2026-03-16"}},
		{"anchored crosses month", Recurrence{Kind: "biweekly", Anchor: "2026-03-02"}, "2026-03-01", "2026-04-01", []string{"2026-03-02", "2026-03-16", "2026-03-30"}},
		{"leap", Recurrence{Kind: "dates", Dates: []string{"2028-02-29"}}, "2028-02-01", "2028-03-01", []string{"2028-02-29"}},
		{"year exception", Recurrence{Kind: "weekly", Weekdays: []int{5}, Exclude: []string{"2027-01-01"}, Include: []string{"2027-01-04"}}, "2026-12-31", "2027-01-06", []string{"2027-01-04"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, e := tt.r.Between(tt.from, tt.to)
			if e != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v %v want %v", got, e, tt.want)
			}
		})
	}
	for _, r := range []Recurrence{{Kind: "weekly", Weekdays: []int{1, 1}}, {Kind: "monthly", Weekdays: []int{1}, Ordinals: []int{6}}, {Kind: "biweekly", Anchor: "2026-02-29"}, {Kind: "dates", Dates: []string{"2026-02-29"}}} {
		if r.Validate() == nil {
			t.Errorf("accepted %+v", r)
		}
	}
}
func TestRegistry(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Registry() {
		if seen[m.Code] || m.SourceURL == "" {
			t.Fatal(m)
		}
		seen[m.Code] = true
	}
	if len(seen) != 23 {
		t.Fatal(len(seen))
	}
}
