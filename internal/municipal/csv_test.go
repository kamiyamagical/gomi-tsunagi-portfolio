package municipal

import (
	"os"
	"testing"
)

func TestChuoAllRegions(t *testing.T) {
	raw, e := os.ReadFile("../../data/reference/chuo_gomitoshigen_20261011.csv")
	if e != nil {
		t.Fatal(e)
	}
	out, e := ConvertCSV("13102", raw, nil)
	if e != nil {
		t.Fatal(e)
	}
	if out.SourceRows != 56 || len(out.Rules) != 224 {
		t.Fatal(out.SourceRows, len(out.Rules))
	}
	for _, r := range out.Rules {
		if r.CategoryID == "bulky" || r.OriginalText == "" || r.Locator == "" {
			t.Fatal(r)
		}
	}
}
func TestJapaneseSchedules(t *testing.T) {
	for _, v := range []string{"月曜日～土曜日", "月曜日・火曜日・水曜日\n金曜日・土曜日", "その月の1回目・3回目の土曜日", "2回目・4回目の水曜日", "第2月曜日"} {
		if _, e := JapaneseSchedule(v); e != nil {
			t.Fatal(v, e)
		}
	}
	for _, v := range []string{"隔週月曜日", "月曜日（ただし一部除く）", "集積所で確認", "", "月・月"} {
		if _, e := JapaneseSchedule(v); e == nil {
			t.Fatal("accepted", v)
		}
	}
}
func TestKotoNeedsAnchor(t *testing.T) {
	raw := []byte("じゅうしょ,住所,地区番号,資源,容器包装プラスチック,燃やすごみ,燃やさないごみ\nあおみ,青海,6,金,水,月・木,（隔週）土\n")
	out, e := ConvertCSV("13108", raw, nil)
	if e != nil || len(out.Rules) != 3 || len(out.Issues) != 1 {
		t.Fatal(out, e)
	}
	out, e = ConvertCSV("13108", raw, map[string]string{"6": "2026-10-24"})
	if e != nil || len(out.Rules) != 4 {
		t.Fatal(out, e)
	}
	if _, e = ConvertCSV("13108", raw, map[string]string{"6": "2026-10-23"}); e == nil {
		t.Fatal("bad anchor weekday")
	}
}

func TestOfficialCSVFixtures(t *testing.T) {
	for _, tt := range []struct {
		code        string
		rows, rules int
	}{{"13102", 56, 224}, {"13105", 33, 132}, {"13106", 39, 117}, {"13112", 118, 472}} {
		t.Run(tt.code, func(t *testing.T) {
			raw, e := os.ReadFile("../../data/reference/municipal/" + tt.code + "-20261024.csv")
			if e != nil {
				t.Fatal(e)
			}
			out, e := ConvertCSV(tt.code, raw, nil)
			if e != nil {
				t.Fatal(e)
			}
			if out.SourceRows != tt.rows || len(out.Rules) != tt.rules || len(out.Issues) != 0 {
				t.Fatal(out.SourceRows, len(out.Rules), out.Issues)
			}
			seen := map[string]bool{}
			for _, r := range out.Rules {
				key := r.AreaKey + ":" + r.CategoryID
				if seen[key] {
					t.Fatal("duplicate", key)
				}
				seen[key] = true
				if e := r.Schedule.Validate(); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
