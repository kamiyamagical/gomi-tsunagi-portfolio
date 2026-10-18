package schedule

import (
	"reflect"
	"testing"
	"time"
)

func TestDates(t *testing.T) {
	now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC) // Monday midnight in Japan, national holiday.
	dates, err := Dates(now, []int{1}, "2026-10-01", "2026-11-30")
	want := []string{"2026-10-12", "2026-10-19", "2026-10-26", "2026-11-02"}
	if err != nil || !reflect.DeepEqual(dates, want) {
		t.Fatalf("%v %v", dates, err)
	}
	dates, err = Dates(now, []int{1}, "2026-10-19", "2026-11-02")
	if err != nil || !reflect.DeepEqual(dates, want[1:3]) {
		t.Fatalf("boundary: %v %v", dates, err)
	}
	dates, err = Dates(now, []int{1}, "2026-11-09", "2027-01-01")
	if err != nil || len(dates) != 0 {
		t.Fatalf("outside: %v %v", dates, err)
	}
	for _, days := range [][]int{nil, {0}, {8}, {1, 1}} {
		if _, err = Dates(now, days, "2026-10-01", "2026-11-01"); err == nil {
			t.Fatal("invalid accepted")
		}
	}
}
