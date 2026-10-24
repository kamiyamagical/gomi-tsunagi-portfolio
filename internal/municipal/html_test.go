package municipal

import (
	"strings"
	"testing"
)

func TestHTMLSpansAndBoundaries(t *testing.T) {
	tables, err := HTMLTables([]byte(`<table><tr><th rowspan="2">地域</th><th colspan="2">区分</th></tr><tr><td>可燃<br>ごみ</td><td>資源</td></tr></table><table><tr><td>別表</td></tr></table>`))
	if err != nil || len(tables) != 2 || len(tables[0]) != 2 || strings.Join(tables[0][1], "/") != "地域/可燃 ごみ/資源" {
		t.Fatalf("%v %v", tables, err)
	}
}
func TestHTMLConversionRetainsExceptions(t *testing.T) {
	raw := []byte(`<table><tr><th>地区</th><th>丁目</th><th>可燃</th><th>不燃</th><th>古紙</th><th>びん</th></tr><tr><td rowspan="2">赤羽</td><td>一丁目（団地を除く）</td><td>月・木</td><td>第1・3火曜日</td><td>水</td><td>金</td></tr><tr><td>団地</td><td>掲示板で確認</td><td>第2・4火曜日</td><td>水</td><td>金</td></tr></table>`)
	out, err := ConvertHTML("13117", raw)
	if err != nil || out.SourceRows != 2 || len(out.Rules) != 7 || len(out.Issues) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if !strings.Contains(out.Rules[0].ScopeNote, "団地を除く") || !out.Rules[0].RequiresConfirmation || out.Rules[0].Locator == "" {
		t.Fatal(out.Rules[0])
	}
	if _, err = ConvertHTML("13117", []byte(strings.ReplaceAll(string(raw), "地区", "町名"))); err == nil {
		t.Fatal("changed header accepted")
	}
}
func TestUnstatedPeriodCannotBeInvented(t *testing.T) {
	source, _ := Lookup("13102")
	d, err := Prepare(source, []byte("invalid csv"))
	if err == nil {
		t.Fatal(d)
	}
	// An unstated period is valid only when neither bound was supplied.
	d = Document{MunicipalityCode: "13102", SourceID: source.SourceID, SourceURL: source.FetchURL, ParserVersion: "test", CoverageNote: "test", PeriodStatus: "not_stated", ValidFrom: "2026-01-01"}
	if err = d.Validate(); err == nil || !strings.Contains(err.Error(), "期間") {
		t.Fatal(err)
	}
}
func TestRepeatedOrdinalAndHalfWidthSeparators(t *testing.T) {
	for _, s := range []string{"第1土曜日、第3土曜日", "毎月2回目・4回目の金", "第1･3月曜日"} {
		r, err := JapaneseSchedule(s)
		if err != nil || r.Kind != "monthly" || len(r.Ordinals) != 2 {
			t.Fatalf("%s: %+v %v", s, r, err)
		}
	}
}

func TestHTMLColumnReorderRejected(t *testing.T) {
	raw := []byte(`<table><tr><th>頭文字</th><th>町名</th><th>丁目</th><th>不燃ごみ</th><th>可燃ごみ</th><th>資源</th></tr><tr><td>あ</td><td>地域</td><td>一</td><td>月</td><td>火</td><td>金</td></tr></table>`)
	if _, err := ConvertHTML("13113", raw); err == nil {
		t.Fatal("reordered category columns accepted")
	}
}
