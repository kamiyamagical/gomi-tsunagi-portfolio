package municipal

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"golang.org/x/text/encoding/japanese"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var monthPattern = regexp.MustCompile(`^([1-5](?:・[1-5])*)([月火水木金土日])$`)

func JapaneseSchedule(text string) (Recurrence, error) {
	v := strings.TrimSpace(text)
	v = strings.NewReplacer("\r\n", "・", "\n", "・", "曜日", "", "毎週", "", "毎月", "", "、", "・", "･", "・", "曜", "", "その月の", "", "番目の", "", "番目", "", "回目の", "", "回目", "", "番目", "", "第", "", "の", "", "〜", "～", " ", "", "　", "", "１", "1", "２", "2", "３", "3", "４", "4", "５", "5").Replace(v)
	names := []string{"月", "火", "水", "木", "金", "土", "日"}
	number := func(s string) int {
		for i, n := range names {
			if s == n {
				return i + 1
			}
		}
		return 0
	}
	if m := monthPattern.FindStringSubmatch(v); m != nil {
		r := Recurrence{Kind: "monthly", Weekdays: []int{number(m[2])}}
		for _, n := range strings.Split(m[1], "・") {
			x, _ := strconv.Atoi(n)
			r.Ordinals = append(r.Ordinals, x)
		}
		return r, r.Validate()
	}
	// Some tables repeat the weekday for each ordinal (第1土曜日、第3土曜日).
	if parts := strings.Split(v, "・"); len(parts) > 1 {
		rec := Recurrence{Kind: "monthly"}
		valid := true
		for _, part := range parts {
			m := monthPattern.FindStringSubmatch(part)
			if m == nil {
				valid = false
				break
			}
			day := number(m[2])
			if len(rec.Weekdays) > 0 && rec.Weekdays[0] != day {
				valid = false
				break
			}
			rec.Weekdays = []int{day}
			n, _ := strconv.Atoi(m[1])
			rec.Ordinals = append(rec.Ordinals, n)
		}
		if valid {
			return rec, rec.Validate()
		}
	}
	r := Recurrence{Kind: "weekly"}
	for _, part := range strings.Split(v, "・") {
		bounds := strings.Split(part, "～")
		if len(bounds) > 2 {
			return r, fmt.Errorf("解釈できない曜日: %s", text)
		}
		a := number(bounds[0])
		b := a
		if len(bounds) == 2 {
			b = number(bounds[1])
		}
		if a == 0 || b < a {
			return r, fmt.Errorf("解釈できない曜日: %s", text)
		}
		for i := a; i <= b; i++ {
			r.Weekdays = append(r.Weekdays, i)
		}
	}
	return r, r.Validate()
}

type Conversion struct {
	Rules      []Rule   `json:"rules"`
	Issues     []string `json:"issues"`
	SourceRows int      `json:"source_rows"`
}

// ConvertCSV preserves address expressions. Missing biweekly anchors are omissions
// recorded in Issues, never silently interpreted as weekly or monthly schedules.
func ConvertCSV(code string, raw []byte, anchors map[string]string) (Conversion, error) {
	out := Conversion{Rules: []Rule{}, Issues: []string{}}
	if len(raw) == 0 || len(raw) > 20*1024*1024 {
		return out, fmt.Errorf("CSVサイズが不正です")
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(raw) {
		var e error
		raw, e = japanese.ShiftJIS.NewDecoder().Bytes(raw)
		if e != nil || bytes.Contains(raw, []byte("\ufffd")) {
			return out, fmt.Errorf("文字コードを解釈できません")
		}
	}
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.FieldsPerRecord = -1
	rows, e := reader.ReadAll()
	if e != nil && e != io.EOF {
		return out, e
	}
	if len(rows) < 2 {
		return out, fmt.Errorf("CSVが空です")
	}
	var header []string
	start := 1
	type column struct {
		index     int
		id, label string
	}
	var columns []column
	switch code {
	case "13102":
		header = []string{"地域", "音", "町名", "丁目", "燃やすごみ", "燃やさないごみ", "プラマーク", "資源", "粗大ごみ"}
		columns = []column{{4, "burnable", "燃やすごみ"}, {5, "nonburnable", "燃やさないごみ"}, {6, "plastic", "プラマーク"}, {7, "resources", "資源"}}
	case "13106":
		header = []string{"索引", "町丁名", "資源", "燃やすごみ", "燃やさないごみ"}
		columns = []column{{2, "resources", "資源"}, {3, "burnable", "燃やすごみ"}, {4, "nonburnable", "燃やさないごみ"}}
	case "13105":
		header = []string{"町名", "丁目", "可燃ごみ（週2回）", "不燃ごみ（月2回）", "資源（新聞、雑誌、雑がみ、段ボール、びん、缶、ペットボトル）（週1回）", "資源（プラスチック）（週1回）", "説明"}
		columns = []column{{2, "burnable", "可燃ごみ"}, {3, "nonburnable", "不燃ごみ"}, {4, "resources", "新聞・雑誌・雑がみ・段ボール・びん・缶・ペットボトル"}, {5, "plastic", "プラスチック"}}
	case "13107":
		header = []string{"町名", "丁目", "古紙・缶・びん・ペットボトルの回収曜日（週1回）", "プラスチックの回収曜日（週1回）", "燃やすごみの収集曜日（週3回）", "燃やさないごみの収集曜日（月2回）"}
		columns = []column{{2, "resources", "古紙・缶・びん・ペットボトル"}, {3, "plastic", "プラスチック"}, {4, "burnable", "燃やすごみ"}, {5, "nonburnable", "燃やさないごみ"}}
		out.Issues = append(out.Issues, "原本の燃やすごみ列見出しは週3回だが行の日程は週2回。見出しと内容の不一致は別資料との確認が必要。")
	case "13108":
		header = []string{"じゅうしょ", "住所", "地区番号", "資源", "容器包装プラスチック", "燃やすごみ", "燃やさないごみ"}
		columns = []column{{3, "resources", "資源"}, {4, "plastic", "容器包装プラスチック"}, {5, "burnable", "燃やすごみ"}, {6, "nonburnable", "燃やさないごみ"}}
	case "13112":
		header = []string{"50音", "町名", "丁目", "資源（週1回）", "可燃ごみ（週2回）", "不燃ごみ（月2回）", "ペットボトル（月2回）", "管轄清掃事務所"}
		start = 2
		columns = []column{{3, "resources", "資源"}, {4, "burnable", "可燃ごみ"}, {5, "nonburnable", "不燃ごみ"}, {6, "pet", "ペットボトル"}}
	default:
		return out, fmt.Errorf("この区のCSVアダプターは未登録です。確認済みJSONを使用してください")
	}
	if strings.Join(rows[start-1], "\x00") != strings.Join(header, "\x00") {
		return out, fmt.Errorf("CSVの列名・順序が変更されています")
	}
	seen := map[string]bool{}
	for i, cells := range rows[start:] {
		if len(cells) != len(header) {
			return out, fmt.Errorf("%d行目の列数が不正です", i+start+1)
		}
		out.SourceRows++
		area := cells[1]
		if code == "13102" {
			area = cells[0] + " / " + cells[2] + " / " + cells[3]
		}
		if code == "13105" || code == "13107" {
			area = cells[0] + " / " + cells[1]
		}
		if code == "13112" {
			area = cells[1] + " / " + cells[2]
		}
		if area == "" {
			return out, fmt.Errorf("地域が空欄です")
		}
		key := Digest([]byte(area))[:24]
		if seen[key] {
			return out, fmt.Errorf("地域行が重複しています: %s", area)
		}
		seen[key] = true
		original, _ := json.Marshal(cells)
		for _, c := range columns {
			var recurrence Recurrence
			var err error
			if strings.Contains(cells[c.index], "隔週") {
				anchor, ok := anchors[cells[2]]
				if !ok {
					out.Issues = append(out.Issues, fmt.Sprintf("%s/%s: 隔週の基準日未確認（地区%s）", area, c.label, cells[2]))
					continue
				}
				recurrence = Recurrence{Kind: "biweekly", Anchor: anchor}
				err = recurrence.Validate()
				if err == nil {
					d, _ := ParseDate(anchor)
					weekday := int(d.Weekday())
					if weekday == 0 {
						weekday = 7
					}
					if !strings.Contains(cells[c.index], []string{"", "月", "火", "水", "木", "金", "土", "日"}[weekday]) {
						err = fmt.Errorf("基準日の曜日が原文と異なります")
					}
				}
			} else {
				recurrence, err = JapaneseSchedule(cells[c.index])
			}
			if err != nil {
				return out, fmt.Errorf("%s/%s: %w", area, c.label, err)
			}
			out.Rules = append(out.Rules, Rule{AreaKey: key, AreaLabel: area, ScopeNote: area, CategoryID: c.id, CategoryLabel: c.label, Family: c.id, Schedule: recurrence, Locator: fmt.Sprintf("CSV record %d column %s", i+start+1, header[c.index]), OriginalText: string(original), RequiresConfirmation: true})
		}
	}
	return out, nil
}
