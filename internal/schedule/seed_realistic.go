package schedule

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gomi-support/internal/database"
)

// SeedRealistic adds 100 fictional households in the reserved demo range 1001–1100.
// Existing rows are preserved; a conflicting label aborts the whole transaction.
func (s Store) SeedRealistic(ctx context.Context, now time.Time) (int, error) {
	c, unlock, err := database.Lock(ctx, s.DB, "demo-seed")
	if err != nil {
		return 0, err
	}
	defer unlock()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var dataset int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM calendar_datasets WHERE active_slot=1").Scan(&dataset); err != nil {
		return 0, err
	}
	// Resolve roles by login rather than assuming account IDs.
	ids := map[string]int64{}
	for login, role := range map[string]string{"field1": "field", "field2": "field"} {
		var id int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE login_name=? AND role=?", login, role).Scan(&id); err != nil {
			return 0, fmt.Errorf("prepare demo account %s: %w", login, err)
		}
		ids[login] = id
	}
	surnames := []string{"佐藤", "鈴木", "高橋", "田中", "伊藤", "渡辺", "山本", "中村", "小林", "加藤", "吉田", "山田", "佐々木", "山口", "松本", "井上", "木村", "林", "斎藤", "清水", "山崎", "森", "池田", "橋本", "阿部"}
	names := []string{"和子", "正雄", "幸子", "清", "節子", "弘", "久美子", "昭夫", "美智子", "修一", "恵子", "健二", "洋子", "誠", "文子", "隆", "千代子", "進", "悦子", "実"}
	settings := []string{
		"82歳・独居。膝の負担があり集積所までの運搬が難しい。袋は本人が玄関の外へ準備する。長女が週末に訪問。",
		"夫78歳・妻76歳の二人暮らし。重い袋の運搬が難しい。夫婦で玄関先まで準備する。",
		"74歳・独居。杖を使用。長男が週2回、ごみの分別と袋詰めを手伝う。本人が玄関外へ出す。",
		"69歳・独居。移動に車いすを使用。訪問介護時に袋をまとめ、合意した屋外の置き場所へ準備する。",
		"86歳・娘と同居。娘が早朝勤務のため、出勤前に玄関外のボックスへ袋を置く。",
		"80歳・独居。聞こえづらさがあるため、連絡は対面でゆっくり説明する。本人による袋の準備は可能。",
		"夫84歳・妻81歳の二人暮らし。二人とも階段での運搬が難しい。玄関外からの搬出を合意済み。",
		"77歳・独居。通院日は午前中不在。収集のための在宅は不要と合意し、前もって指定場所に袋を準備する。",
		"72歳・息子と同居。息子の出勤前に袋を玄関外へ出す。予定変更の本人連絡は夕方を希望。",
		"88歳・独居。近隣に住む姪が分別を補助。本人と姪が指定した玄関外のケースへ袋を準備する。",
	}
	points := []string{"玄関外右手のふた付きボックス", "玄関外左側の青いかご", "門扉内側の屋外ごみケース", "玄関外の指定マット上", "玄関外のふた付き収納ケース"}
	buildings := []string{"さくらハイツ", "リバーサイドコート", "みどりマンション", "つばき荘", "ひだまり住宅"}
	count := 0
	for i := 0; i < 100; i++ {
		id := 1001 + i
		label := fmt.Sprintf("%s %s", surnames[i%25], names[(i/25*5+i%25)%20])
		var existing string
		err = tx.QueryRowContext(ctx, "SELECT label FROM households WHERE id=?", id).Scan(&existing)
		if err == nil {
			if existing != label && existing != label+"（架空）" {
				return 0, fmt.Errorf("household ID %d already belongs to another record", id)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
		district := []string{"勝どき", "月島", "佃"}[i%3]
		var days string
		if err = tx.QueryRowContext(ctx, "SELECT weekdays FROM collection_rules WHERE dataset_id=? AND district=? AND waste_type='burnable'", dataset, district).Scan(&days); err != nil {
			return 0, err
		}
		method := "phone"
		contact := "本人へ電話。午前9〜11時希望"
		if i%10 == 5 {
			method = "in_person"
			contact = "本人へ対面で説明。必要に応じて紙の案内を併用"
		}
		if i%10 == 8 {
			contact = "本人へ電話。午後17〜18時希望。同居家族への伝言のみで本人伝達済みにしない"
		}
		action := "report_only"
		if i%3 == 0 {
			action = "contact_desk"
		}
		address := fmt.Sprintf("東京都中央区%s・%s%d号棟", district, buildings[i%5], i/15+1)
		notes := settings[i%10] + "室内には入らず、合意した屋外の袋だけを回収する。"
		_, err = tx.ExecContext(ctx, `INSERT INTO households (id,label,district,building_address,address_verified,room,collection_point,work_notes,contact_method,private_contact,no_waste_action) VALUES (?,?,?,?,FALSE,?,?,?,?,?,?)`, id, label, district, address, fmt.Sprintf("%d号室", 101+(i/5)%8*100+i%5), points[i%5], notes, method, contact, action)
		if err != nil {
			return 0, err
		}
		var assignee any = ids[fmt.Sprintf("field%d", i%2+1)]
		if i%10 == 9 {
			assignee = nil
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO support_plans (id,household_id,waste_type,weekdays,valid_from,valid_until,assigned_to,confirmed_dataset_id) VALUES (?,?,'burnable',?,?,?,?,?)`, id, id, days, now.In(Tokyo).AddDate(0, 0, -7).Format(time.DateOnly), now.In(Tokyo).AddDate(1, 0, 0).Format(time.DateOnly), assignee, dataset)
		if err != nil {
			return 0, err
		}

		count++
	}
	if _, err = restrictDemoFamilyAccess(ctx, tx, now); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
