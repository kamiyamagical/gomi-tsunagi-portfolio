package municipal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"golang.org/x/net/html"
	"strings"
)

// HTMLTables expands rowspan and colspan within each table. Nested tables are
// kept separate; text and line breaks are preserved for provenance.
func HTMLTables(raw []byte) ([][][]string, error) {
	root, e := html.Parse(bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	var tables [][][]string
	var text func(*html.Node) string
	text = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		if n.Type == html.ElementNode && n.Data == "br" {
			return " "
		}
		var b strings.Builder
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			b.WriteString(text(c))
		}
		return b.String()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "table" {
			type span struct {
				value string
				left  int
			}
			spans := map[int]span{}
			var rows [][]string
			var rowWalk func(*html.Node)
			rowWalk = func(x *html.Node) {
				if x != n && x.Type == html.ElementNode && x.Data == "table" {
					return
				}
				if x.Type == html.ElementNode && x.Data == "tr" {
					row := []string{}
					col := 0
					inherited := func() {
						for {
							v, ok := spans[col]
							if !ok {
								break
							}
							row = append(row, v.value)
							v.left--
							if v.left == 0 {
								delete(spans, col)
							} else {
								spans[col] = v
							}
							col++
						}
					}
					for cell := x.FirstChild; cell != nil; cell = cell.NextSibling {
						if cell.Type != html.ElementNode || (cell.Data != "td" && cell.Data != "th") {
							continue
						}
						inherited()
						rs, cs := 1, 1
						for _, a := range cell.Attr {
							if a.Key == "rowspan" {
								fmt.Sscan(a.Val, &rs)
							}
							if a.Key == "colspan" {
								fmt.Sscan(a.Val, &cs)
							}
						}
						if rs < 1 || rs > 1000 || cs < 1 || cs > 100 {
							continue
						}
						value := strings.Join(strings.Fields(text(cell)), " ")
						for i := 0; i < cs; i++ {
							row = append(row, value)
							if rs > 1 {
								spans[col] = span{value, rs - 1}
							}
							col++
						}
					}
					inherited()
					if len(row) > 0 {
						rows = append(rows, row)
					}
					return
				}
				for c := x.FirstChild; c != nil; c = c.NextSibling {
					rowWalk(c)
				}
			}
			rowWalk(n)
			if len(rows) > 0 {
				tables = append(tables, rows)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return tables, nil
}

// ConvertHTML accepts only recognized schedule tables. Unsupported cells remain
// explicit issues, never guessed collection dates.
func ConvertHTML(code string, raw []byte) (Conversion, error) {
	out := Conversion{Rules: []Rule{}, Issues: []string{}}
	tables, e := HTMLTables(raw)
	if e != nil {
		return out, e
	}
	type column struct {
		index     int
		id, label string
	}
	var width int
	var areas []int
	var columns []column
	var marker string
	switch code {
	case "13104":
		width = 7
		areas = []int{1}
		columns = []column{{2, "resources", "資源"}, {3, "burnable", "燃やすごみ"}, {4, "nonburnable", "金属・陶器・ガラスごみ"}}
		marker = "集積所の住所"
	case "13106":
		width = 5
		areas = []int{1}
		columns = []column{{2, "resources", "資源"}, {3, "burnable", "燃やすごみ"}, {4, "nonburnable", "燃やさないごみ"}}
		marker = "町丁名"
	case "13120":
		width = 8
		areas = []int{0, 1}
		columns = []column{{2, "burnable", "可燃ごみ"}, {3, "nonburnable", "不燃ごみ"}, {4, "paper_plastic", "容器包装プラスチック・古紙"}, {5, "bottles_cans", "びん・缶"}, {6, "pet", "ペットボトル"}}
		marker = "ペット"
	case "13109":
		width = 5
		areas = []int{0, 1}
		columns = []column{{2, "burnable", "燃やすごみ"}, {3, "nonburnable", "陶器・ガラス・金属"}, {4, "resources", "資源"}}
		marker = "陶器・ガラス・金属"
	case "13118":
		width = 6
		areas = []int{0}
		columns = []column{{1, "burnable", "燃やすごみ"}, {2, "nonburnable", "燃やさないごみ"}, {3, "plastic", "プラスチック"}}
		marker = "プラスチックの回収日"
	case "13119":
		width = 6
		areas = []int{0}
		columns = []column{{1, "resources", "資源"}, {2, "burnable", "可燃ごみ"}, {3, "nonburnable", "不燃ごみ"}}
		marker = "地域別カレンダー番号"
	case "13113":
		width = 6
		areas = []int{1, 2}
		columns = []column{{3, "burnable", "可燃ごみ"}, {4, "nonburnable", "不燃ごみ"}, {5, "resources", "資源"}}
		marker = "頭文字"
	case "13114":
		width = 6
		areas = []int{0, 1}
		columns = []column{{2, "plastic", "資源プラスチック"}, {3, "bottles_cans_pet", "びん・缶・ペットボトル"}, {4, "burnable", "燃やすごみ"}, {5, "nonburnable", "陶器・ガラス・金属ごみ"}}
		marker = "町名（50音順）"
	case "13117":
		width = 6
		areas = []int{0, 1}
		columns = []column{{2, "burnable", "可燃ごみ"}, {3, "nonburnable", "不燃ごみ"}, {4, "paper_plastic", "古紙・プラスチック"}, {5, "bottles_cans_pet", "びん・缶・ペットボトル"}}
		marker = "地区"
	case "13123":
		width = 6
		areas = []int{0, 1}
		columns = []column{{2, "resources", "資源"}, {3, "burnable", "燃やすごみ"}, {4, "nonburnable", "燃やさないごみ"}}
		marker = "管轄の清掃事務所"
	default:
		return out, fmt.Errorf("HTMLの列対応が未確認です")
	}
	seen := map[string]bool{}
	for ti, rows := range tables {
		if len(rows) == 0 || !strings.Contains(strings.Join(rows[0], " "), marker) {
			continue
		}
		if code == "13118" && (len(rows[0]) == 4 || len(rows[0]) == 6) {
			width = len(rows[0])
		}
		if code == "13109" {
			if len(rows[0]) == 6 {
				width = 6
				areas = []int{0, 1, 2}
				columns = []column{{3, "burnable", "燃やすごみ"}, {4, "nonburnable", "陶器・ガラス・金属"}, {5, "resources", "資源"}}
			} else {
				width = 5
				areas = []int{0, 1}
				columns = []column{{2, "burnable", "燃やすごみ"}, {3, "nonburnable", "陶器・ガラス・金属"}, {4, "resources", "資源"}}
			}
		}

		// Verify every mapped category column, not just one table marker. A
		// reordered header must not silently attach dates to the wrong category.
		for _, c := range columns {
			if c.index >= len(rows[0]) {
				return out, fmt.Errorf("列構造の変更: table%d", ti+1)
			}
			header := strings.Join(strings.Fields(rows[0][c.index]), "")
			tokens := map[string][]string{"burnable": {"可燃", "燃やす"}, "nonburnable": {"不燃", "燃やさない", "金属"}, "resources": {"資源"}, "plastic": {"プラスチック"}, "paper_plastic": {"古紙"}, "bottles_cans": {"びん"}, "bottles_cans_pet": {"びん"}, "pet": {"ペット"}}[c.id]
			matched := false
			for _, token := range tokens {
				if strings.Contains(header, token) {
					matched = true
				}
			}
			if !matched {
				return out, fmt.Errorf("列見出しの変更: table%d column%d: %s", ti+1, c.index+1, header)
			}
		}
		for ri, row := range rows[1:] {
			if len(row) != width {
				out.Issues = append(out.Issues, fmt.Sprintf("table%d row%d: 列数%d（期待%d）", ti+1, ri+2, len(row), width))
				continue
			}
			if strings.Contains(strings.Join(row, " "), marker) {
				continue
			}
			var parts []string
			for _, i := range areas {
				parts = append(parts, row[i])
			}
			area := strings.Join(parts, " / ")
			key := Digest([]byte(area))[:24]
			if seen[key] {
				return out, fmt.Errorf("地域重複: %s", area)
			}
			seen[key] = true
			out.SourceRows++
			original, _ := json.Marshal(row)
			for _, c := range columns {
				value := row[c.index]
				if code == "13123" {
					value = strings.TrimSpace(strings.TrimPrefix(value, c.label))
				}
				rec, e := JapaneseSchedule(value)
				if e != nil {
					out.Issues = append(out.Issues, fmt.Sprintf("%s/%s: %s", area, c.label, value))
					continue
				}
				out.Rules = append(out.Rules, Rule{AreaKey: key, AreaLabel: area, ScopeNote: area, CategoryID: c.id, CategoryLabel: c.label, Family: c.id, Schedule: rec, Locator: fmt.Sprintf("HTML table %d row %d column %d", ti+1, ri+2, c.index+1), OriginalText: string(original), RequiresConfirmation: true})
			}
		}
	}
	if len(out.Rules) == 0 {
		return out, fmt.Errorf("確認済みの列構造に一致する収集表がありません")
	}
	return out, nil
}
