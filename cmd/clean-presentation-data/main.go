// clean-presentation-data updates display text, preserving workflow states and original request hashes.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"log"
	"os"
	"regexp"
	"strings"
	"time"
)

type change struct {
	Table, Key, Column string
	ID                 int64
	Before, After      string
}

var marker = regexp.MustCompile(`(?i)架空|demo|デモ|ダミー|dummy|サンプル|sample|リハーサル|発表用|検証用|想定`)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	apply := flag.Bool("apply", false, "保存前の値をバックアップして更新")
	flag.Parse()
	if err := config.Load(); err != nil {
		return err
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	replacements := []string{
		"（架空連絡先・電話番号なし・発信不可）", "", "（架空連絡先・発信不可）", "", "（架空住所・実訪問不可）", "", "（架空設定）", "", "（架空）", "",
		"架空データ・実訪問禁止。", "", "架空データ・実訪問禁止", "室内には入らず、玄関外に準備された袋を回収する。",
		"架空連絡先・発信不可", "本人へ電話。連絡先は窓口の連絡先台帳を参照。", "架空101号室", "101号室",
		"架空デモ：", "", "【発表デモ・架空】", "", "【架空運用】", "", "【発表リハーサル・架空】", "", "【発表用・架空】", "", "電話で確認した想定。", "電話で確認。",
	}
	for i, name := range schedule.InitialHouseholdNames {
		replacements = append(replacements, fmt.Sprintf("架空世帯%02d", i+1), name)
	}
	for i, login := range []string{"desk1", "desk2", "field1", "field2", "supporter1", "supporter2"} {
		replacements = append(replacements, "架空"+login, []string{"窓口担当 田村", "窓口担当 岡田", "収集担当 石川", "収集担当 藤田", "関係者 佐藤", "関係者 鈴木"}[i])
	}
	replace := strings.NewReplacer(replacements...)
	var changes []change
	specs := []struct {
		table, key string
		columns    []string
	}{
		{"accounts", "id", []string{"display_name"}},
		{"households", "id", []string{"label", "building_address", "room", "collection_point", "work_notes", "private_contact"}},
		{"visit_reports", "visit_id", []string{"note"}},
		{"suspensions", "id", []string{"requester_name", "evidence_note", "rejection_reason"}},
		{"notice_records", "id", []string{"recipient"}},
		{"followup_cases", "id", []string{"resolution"}},
	}
	unresolved := 0
	for _, spec := range specs {
		for _, column := range spec.columns {
			where := ""
			// New case audit records are immutable. Do not rewrite their final result.
			if spec.table == "followup_cases" {
				where = " WHERE NOT EXISTS (SELECT 1 FROM followup_case_events e WHERE e.case_id=followup_cases.id)"
			}
			rows, e := tx.QueryContext(ctx, fmt.Sprintf("SELECT `%s`,`%s` FROM `%s`%s FOR UPDATE", spec.key, column, spec.table, where))
			if e != nil {
				return e
			}
			for rows.Next() {
				var id int64
				var before string
				if e = rows.Scan(&id, &before); e != nil {
					rows.Close()
					return e
				}
				after := strings.TrimSpace(replace.Replace(before))
				if spec.table == "households" && column == "building_address" && before == "架空住所（地図利用不可）" && id >= 1 && id <= 10 {
					after = fmt.Sprintf("東京都中央区%s・さくら住宅%d号棟", []string{"勝どき", "月島", "佃"}[(id-1)%3], id)
				}
				if marker.MatchString(after) {
					log.Printf("要確認 %s.%s id=%d: %s", spec.table, column, id, after)
					unresolved++
				}
				if after != before {
					changes = append(changes, change{spec.table, spec.key, column, id, before, after})
				}
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return e
			}
		}
	}
	log.Printf("変更対象: %d項目、未解決: %d項目", len(changes), unresolved)
	if !*apply {
		return nil
	}
	if unresolved > 0 {
		return fmt.Errorf("未解決の文言を確認してください")
	}
	if len(changes) == 0 {
		return nil
	}
	if err = os.MkdirAll("output", 0700); err != nil {
		return err
	}
	path := "output/presentation-text-backup-" + time.Now().Format("20060102-150405.000000000") + ".json"
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(changes)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	for _, c := range changes {
		if _, err = tx.ExecContext(ctx, fmt.Sprintf("UPDATE `%s` SET `%s`=? WHERE `%s`=?", c.Table, c.Column, c.Key), c.After, c.ID); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	log.Printf("更新完了。バックアップ: %s", path)
	return nil
}
