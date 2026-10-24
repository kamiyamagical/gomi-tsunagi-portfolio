package schedule

import (
	"context"
	"fmt"
	"gomi-support/internal/database"
	"time"
)

var InitialHouseholdNames = []string{"石井 和子", "遠藤 正雄", "青木 幸子", "坂本 清", "藤井 節子", "西村 弘", "福田 久美子", "太田 昭夫", "三浦 美智子", "岡本 修一"}

// Seed adds demo rows once. Reruns never reset agreed plans or existing work.
// Accounts are disabled until credentials are configured in stage 3.
func (s Store) Seed(ctx context.Context, now time.Time) error {
	c, unlock, err := database.Lock(ctx, s.DB, "demo-seed")
	if err != nil {
		return err
	}
	defer unlock()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var dataset int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM calendar_datasets WHERE active_slot=1").Scan(&dataset); err != nil {
		return err
	}
	for i, role := range []string{"desk", "desk", "field", "field", "supporter", "supporter"} {
		if _, err = tx.ExecContext(ctx, `INSERT INTO accounts (id,login_name,display_name,role) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, i+1, fmt.Sprintf("%s%d", role, i%2+1), []string{"窓口担当 田村", "窓口担当 岡田", "収集担当 石川", "収集担当 藤田", "関係者 佐藤", "関係者 鈴木"}[i], role); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT IGNORE INTO account_municipalities(account_id,municipality_code) SELECT id,'13102' FROM accounts WHERE id IN (1,2,3,4)`); err != nil {
		return err
	}
	for i := 1; i <= 10; i++ {
		district := []string{"勝どき", "月島", "佃"}[(i-1)%3]
		action := "report_only"
		if i%2 == 0 {
			action = "contact_desk"
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO households
 (id,label,district,building_address,room,collection_point,work_notes,contact_method,private_contact,no_waste_action)
 VALUES (?,?,?,?, '101号室','合意済みの玄関前','室内には入らず、玄関外に準備された袋を回収する。','phone','本人へ電話。連絡先は窓口の連絡先台帳を参照。',?) ON DUPLICATE KEY UPDATE id=id`, i, InitialHouseholdNames[i-1], district, fmt.Sprintf("東京都中央区%s・さくら住宅%d号棟", district, i), action); err != nil {
			return err
		}
		// Keep the agreed fixture independent of future public changes.
		days := []string{"[1,4]", "[2,5]", "[3,6]"}[(i-1)%3]
		if i == 1 {
			days = "[1]"
		} // Individually agreed subset is not itself a review trigger.
		var assignee any = int64(3 + (i % 2))
		if i == 10 {
			assignee = nil
		}
		from := now.In(Tokyo).AddDate(0, 0, -7).Format(time.DateOnly)
		until := now.In(Tokyo).AddDate(1, 0, 0).Format(time.DateOnly)
		if i == 9 {
			from = now.In(Tokyo).AddDate(0, 0, 7).Format(time.DateOnly)
		}
		if i == 10 {
			until = now.In(Tokyo).AddDate(0, 0, 14).Format(time.DateOnly)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO support_plans (id,household_id,waste_type,weekdays,valid_from,valid_until,assigned_to,confirmed_dataset_id)
 VALUES (?,?,'burnable',?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, i, i, days, from, until, assignee, dataset); err != nil {
			return err
		}
		if i <= 2 {
			if _, err = tx.ExecContext(ctx, `INSERT INTO household_access_grants (account_id,household_id,active,approved_at)
 VALUES (?,?,TRUE,?) ON DUPLICATE KEY UPDATE account_id=account_id`, 5+i%2, i, now.UTC()); err != nil {
				return err
			}
		}
	}
	if _, err = restrictDemoFamilyAccess(ctx, tx, now); err != nil {
		return err
	}
	return tx.Commit()
}
