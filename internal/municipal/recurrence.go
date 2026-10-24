package municipal

import (
	"fmt"
	"sort"
	"time"
)

var Tokyo = time.FixedZone("Asia/Tokyo", 9*60*60)

// Recurrence distinguishes monthly occurrences from an anchored 14-day cycle.
// Exclusions win over inclusions. All date strings are Tokyo civil dates.
type Recurrence struct {
	Kind     string   `json:"kind"`
	Weekdays []int    `json:"weekdays,omitempty"`
	Ordinals []int    `json:"ordinals,omitempty"`
	Anchor   string   `json:"anchor,omitempty"`
	Dates    []string `json:"dates,omitempty"`
	Include  []string `json:"include,omitempty"`
	Exclude  []string `json:"exclude,omitempty"`
}

func ParseDate(v string) (time.Time, error) {
	d, e := time.ParseInLocation(time.DateOnly, v, Tokyo)
	if e != nil || d.Format(time.DateOnly) != v {
		return time.Time{}, fmt.Errorf("日付はYYYY-MM-DDで指定してください")
	}
	return d, nil
}
func (r Recurrence) Validate() error {
	check := func(a []int, max int) bool {
		seen := map[int]bool{}
		for _, n := range a {
			if n < 1 || n > max || seen[n] {
				return false
			}
			seen[n] = true
		}
		return true
	}
	if !check(r.Weekdays, 7) || !check(r.Ordinals, 5) {
		return fmt.Errorf("曜日・回数が不正または重複しています")
	}
	switch r.Kind {
	case "weekly":
		if len(r.Weekdays) == 0 || len(r.Ordinals) > 0 || r.Anchor != "" || len(r.Dates) > 0 {
			return fmt.Errorf("毎週の規則が不正です")
		}
	case "monthly":
		if len(r.Weekdays) != 1 || len(r.Ordinals) == 0 || r.Anchor != "" || len(r.Dates) > 0 {
			return fmt.Errorf("毎月の規則が不正です")
		}
	case "biweekly":
		if _, e := ParseDate(r.Anchor); e != nil {
			return e
		}
		if len(r.Weekdays) > 0 || len(r.Ordinals) > 0 || len(r.Dates) > 0 {
			return fmt.Errorf("隔週は基準日だけを指定してください")
		}
	case "dates":
		if len(r.Dates) == 0 || len(r.Weekdays) > 0 || len(r.Ordinals) > 0 || r.Anchor != "" {
			return fmt.Errorf("指定日が不正です")
		}
	default:
		return fmt.Errorf("日程の種類が不正です")
	}
	for _, list := range [][]string{r.Dates, r.Include, r.Exclude} {
		seen := map[string]bool{}
		for _, v := range list {
			if _, e := ParseDate(v); e != nil {
				return e
			}
			if seen[v] {
				return fmt.Errorf("日付が重複しています")
			}
			seen[v] = true
		}
	}
	return nil
}
func contains[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
func (r Recurrence) Matches(d time.Time) bool {
	key := d.In(Tokyo).Format(time.DateOnly)
	if contains(r.Exclude, key) {
		return false
	}
	if contains(r.Include, key) {
		return true
	}
	d, _ = ParseDate(key)
	weekday := int(d.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	switch r.Kind {
	case "weekly":
		return contains(r.Weekdays, weekday)
	case "monthly":
		return contains(r.Weekdays, weekday) && contains(r.Ordinals, (d.Day()-1)/7+1)
	case "biweekly":
		anchor, e := ParseDate(r.Anchor)
		return e == nil && int(d.Sub(anchor).Hours()/24)%14 == 0
	case "dates":
		return contains(r.Dates, key)
	}
	return false
}
func (r Recurrence) Between(from, until string) ([]string, error) {
	if e := r.Validate(); e != nil {
		return nil, e
	}
	a, e := ParseDate(from)
	if e != nil {
		return nil, e
	}
	b, e := ParseDate(until)
	if e != nil {
		return nil, e
	}
	if !a.Before(b) || b.Sub(a) > 3660*24*time.Hour {
		return nil, fmt.Errorf("期間が不正です（上限10年）")
	}
	out := []string{}
	for d := a; d.Before(b); d = d.AddDate(0, 0, 1) {
		if r.Matches(d) {
			out = append(out, d.Format(time.DateOnly))
		}
	}
	return out, nil
}
func (r Recurrence) Canonical() Recurrence {
	r.Weekdays = append([]int(nil), r.Weekdays...)
	r.Ordinals = append([]int(nil), r.Ordinals...)
	r.Dates = append([]string(nil), r.Dates...)
	r.Include = append([]string(nil), r.Include...)
	r.Exclude = append([]string(nil), r.Exclude...)
	sort.Ints(r.Weekdays)
	sort.Ints(r.Ordinals)
	sort.Strings(r.Dates)
	sort.Strings(r.Include)
	sort.Strings(r.Exclude)
	return r
}
