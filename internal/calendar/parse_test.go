package calendar

import (
	"bytes"
	"encoding/csv"
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../data/reference/chuo_gomitoshigen_20261011.csv")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestFixture(t *testing.T) {
	rows, err := Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 56 {
		t.Fatalf("records = %d", len(rows))
	}
	want := map[string][]int{"勝どき": {1, 4}, "月島": {2, 5}, "佃": {3, 6}}
	newlines := 0
	for _, row := range rows {
		if len(row.Original) != 9 {
			t.Fatal("lost columns")
		}
		for _, cell := range row.Original {
			if strings.Contains(cell, "\n") {
				newlines++
			}
		}
		if days, ok := want[row.District]; ok {
			if !reflect.DeepEqual(days, row.Weekdays) {
				t.Errorf("%s = %v", row.District, row.Weekdays)
			}
			delete(want, row.District)
		}
	}
	if newlines != 1 || len(want) != 0 {
		t.Fatalf("newlines=%d missing=%v", newlines, want)
	}
}

func changedCSV(t *testing.T, mutate func([][]string) [][]string) []byte {
	t.Helper()
	decoded, err := japanese.ShiftJIS.NewDecoder().Bytes(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(decoded)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.WriteAll(mutate(rows)); err != nil {
		t.Fatal(err)
	}
	raw, err := japanese.ShiftJIS.NewEncoder().Bytes(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestInvalidCSV(t *testing.T) {
	cases := map[string]func([][]string) [][]string{
		"header":         func(r [][]string) [][]string { r[0][4] = "別の列"; return r },
		"missing column": func(r [][]string) [][]string { r[1] = r[1][:8]; return r },
		"duplicate":      func(r [][]string) [][]string { return append(r, r[1]) },
		"missing district": func(r [][]string) [][]string {
			for i, v := range r {
				if v[2] == "佃" {
					return append(r[:i], r[i+1:]...)
				}
			}
			return r
		},
		"invalid weekday": func(r [][]string) [][]string { r[1][4] = "不明"; return r },
		"changed coverage": func(r [][]string) [][]string {
			for _, v := range r {
				if v[2] == "佃" {
					v[3] = "1丁目"
				}
			}
			return r
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(changedCSV(t, change)); err == nil {
				t.Fatal("invalid CSV accepted")
			}
		})
	}
	for _, raw := range [][]byte{nil, bytes.Repeat([]byte{'x'}, MaxBytes+1), {0x81}} {
		if _, err := Parse(raw); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}

func TestFutureRecordCountAndQuotedCells(t *testing.T) {
	raw := changedCSV(t, func(r [][]string) [][]string {
		extra := append([]string(nil), r[1]...)
		extra[2] = "追加地区"
		extra[8] = "引用\"符,と\n改行"
		return append(r, extra)
	})
	rows, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 57 || rows[56].Original[8] != "引用\"符,と\n改行" {
		t.Fatal("future rows or quoted content lost")
	}
}

func TestWeekdayPatterns(t *testing.T) {
	for input, want := range map[string][]int{"月曜日～土曜日": {1, 2, 3, 4, 5, 6}, "月曜日・火曜日・水曜日\n金曜日・土曜日": {1, 2, 3, 5, 6}} {
		got, err := parseWeekdays(input)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: %v %v", input, got, err)
		}
	}
	for _, input := range []string{"", "月曜日・月曜日", "土曜日～月曜日", "月曜日～不明"} {
		if _, err := parseWeekdays(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
