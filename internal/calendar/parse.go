package calendar

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"golang.org/x/text/encoding/japanese"
)

const SourceURL = "https://www.city.chuo.lg.jp/documents/984/gomitoshigen.csv"
const MaxBytes = 5 * 1024 * 1024

var columns = []string{"地域", "音", "町名", "丁目", "燃やすごみ", "燃やさないごみ", "プラマーク", "資源", "粗大ごみ"}
var targetDistricts = []string{"勝どき", "月島", "佃"}

type Row struct {
	District string
	Chome    string
	Weekdays []int
	Original []string
}

func Parse(raw []byte) ([]Row, error) {
	if len(raw) == 0 || len(raw) > MaxBytes {
		return nil, errors.New("CSVのサイズが不正です（上限5 MiB）")
	}
	decoded, err := japanese.ShiftJIS.NewDecoder().Bytes(raw)
	if err != nil || bytes.Contains(decoded, []byte("\ufffd")) {
		return nil, errors.New("CP932の文字コードを解釈できません")
	}
	r := csv.NewReader(bytes.NewReader(decoded))
	r.FieldsPerRecord = len(columns)
	header, err := r.Read()
	if err != nil {
		return nil, errors.New("CSVのヘッダーを読み取れません")
	}
	if strings.Join(header, "\x00") != strings.Join(columns, "\x00") {
		return nil, errors.New("CSVの9列の名前または順番が異なります")
	}
	rows := []Row{}
	seen := map[string]bool{}
	targets := map[string]int{}
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSVの%d行目を読み取れません", len(rows)+2)
		}
		// 浜離宮庭園など、丁目が空欄の正規の行も原文のまま保持する。
		if strings.TrimSpace(cells[0]) == "" || strings.TrimSpace(cells[2]) == "" {
			return nil, errors.New("地域・町名が不足しています")
		}
		key := cells[0] + "\x00" + cells[2] + "\x00" + cells[3]
		if seen[key] {
			return nil, errors.New("地区の行が重複しています")
		}
		seen[key] = true
		days, err := parseWeekdays(cells[4])
		if err != nil {
			return nil, fmt.Errorf("CSVの%d行目の燃やすごみ曜日が不正です", len(rows)+2)
		}
		for _, district := range targetDistricts {
			if cells[2] == district {
				if cells[0] != "月島" || cells[3] != "全域" {
					return nil, errors.New("対象地区の範囲が変更されています")
				}
				targets[district]++
			}
		}
		rows = append(rows, Row{District: cells[2], Chome: cells[3], Weekdays: days, Original: cells})
	}
	for _, district := range targetDistricts {
		if targets[district] != 1 {
			return nil, errors.New("対象3地区の行が不足または重複しています")
		}
	}
	return rows, nil
}

// Weekdays use ISO numbers (Monday=1, Sunday=7). Raw cells stay unchanged.
func parseWeekdays(value string) ([]int, error) {
	names := map[string]int{"月曜日": 1, "火曜日": 2, "水曜日": 3, "木曜日": 4, "金曜日": 5, "土曜日": 6, "日曜日": 7}
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "・"), "\n", "・")
	value = strings.ReplaceAll(value, "〜", "～")
	seen := map[int]bool{}
	for _, part := range strings.Split(value, "・") {
		bounds := strings.Split(strings.TrimSpace(part), "～")
		start := names[bounds[0]]
		end := start
		if len(bounds) == 2 {
			end = names[bounds[1]]
		}
		if len(bounds) > 2 || start == 0 || end < start {
			return nil, errors.New("invalid weekdays")
		}
		for day := start; day <= end; day++ {
			if seen[day] {
				return nil, errors.New("duplicate weekday")
			}
			seen[day] = true
		}
	}
	days := make([]int, 0, len(seen))
	for day := range seen {
		days = append(days, day)
	}
	sort.Ints(days)
	return days, nil
}
