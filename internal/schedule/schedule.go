package schedule

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"gomi-support/internal/database"
)

var Tokyo = time.FixedZone("Asia/Tokyo", 9*60*60)

type Plan struct {
	ConfirmedWeekdays []int  `json:"confirmed_public_weekdays"`
	CurrentWeekdays   []int  `json:"current_public_weekdays"`
	ID                int64  `json:"id"`
	HouseholdID       int64  `json:"household_id"`
	Label             string `json:"label"`
	District          string `json:"district"`
	Weekdays          []int  `json:"agreed_weekdays"`
	ValidFrom         string `json:"valid_from"`
	ValidUntil        string `json:"valid_until_exclusive"`
	AssignedTo        *int64 `json:"assigned_to"`
	NeedsReview       bool   `json:"needs_review"`
}

// Dates intersects [today,today+28) with [validFrom,validUntil); holidays do not shift dates.
func Dates(now time.Time, weekdays []int, validFrom, validUntil string) ([]string, error) {
	start, err := time.ParseInLocation(time.DateOnly, validFrom, Tokyo)
	if err != nil {
		return nil, err
	}
	end, err := time.ParseInLocation(time.DateOnly, validUntil, Tokyo)
	if err != nil {
		return nil, err
	}
	if !start.Before(end) {
		return nil, fmt.Errorf("invalid plan period")
	}
	allowed := map[int]bool{}
	for _, d := range weekdays {
		if d < 1 || d > 7 || allowed[d] {
			return nil, fmt.Errorf("invalid plan weekday")
		}
		allowed[d] = true
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("empty plan weekdays")
	}
	local := now.In(Tokyo)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, Tokyo)
	dates := []string{}
	for i := 0; i < 28; i++ {
		d := today.AddDate(0, 0, i)
		day := int(d.Weekday())
		if day == 0 {
			day = 7
		}
		if !d.Before(start) && d.Before(end) && allowed[day] {
			dates = append(dates, d.Format(time.DateOnly))
		}
	}
	return dates, nil
}

type Store struct{ DB *sql.DB }

// Plans compares the confirmed public weekdays, not the individually agreed weekdays.
func (s Store) Plans(ctx context.Context) ([]Plan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id,p.household_id,h.label,h.district,p.weekdays,
 DATE_FORMAT(p.valid_from,'%Y-%m-%d'),DATE_FORMAT(p.valid_until,'%Y-%m-%d'),p.assigned_to,
 NOT (old.weekdays = current_rule.weekdays), old.weekdays, current_rule.weekdays
 FROM support_plans p JOIN households h ON h.id=p.household_id
 JOIN calendar_datasets active ON active.active_slot=1
 JOIN collection_rules old ON old.dataset_id=p.confirmed_dataset_id AND old.district=h.district AND old.waste_type=p.waste_type
 JOIN collection_rules current_rule ON current_rule.dataset_id=active.id AND current_rule.district=h.district AND current_rule.waste_type=p.waste_type
 ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plans := []Plan{}
	for rows.Next() {
		var p Plan
		var days, confirmed, current []byte
		if err := rows.Scan(&p.ID, &p.HouseholdID, &p.Label, &p.District, &days, &p.ValidFrom, &p.ValidUntil, &p.AssignedTo, &p.NeedsReview, &confirmed, &current); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(days, &p.Weekdays); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(confirmed, &p.ConfirmedWeekdays); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(current, &p.CurrentWeekdays); err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, rows.Err()
}

func (s Store) Generate(ctx context.Context, now time.Time) (int64, error) {
	c, unlock, err := database.Lock(ctx, s.DB, "visit-generation")
	if err != nil {
		return 0, err
	}
	defer unlock()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var active int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM calendar_datasets WHERE active_slot=1").Scan(&active); err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,household_id,weekdays,DATE_FORMAT(valid_from,'%Y-%m-%d'),DATE_FORMAT(valid_until,'%Y-%m-%d'),assigned_to FROM support_plans ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var plans []Plan
	for rows.Next() {
		var p Plan
		var days []byte
		if err = rows.Scan(&p.ID, &p.HouseholdID, &days, &p.ValidFrom, &p.ValidUntil, &p.AssignedTo); err != nil {
			rows.Close()
			return 0, err
		}
		if err = json.Unmarshal(days, &p.Weekdays); err != nil {
			rows.Close()
			return 0, err
		}
		plans = append(plans, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	var count int64
	for _, p := range plans {
		dates, err := Dates(now, p.Weekdays, p.ValidFrom, p.ValidUntil)
		if err != nil {
			return 0, err
		}
		for _, date := range dates {
			// A duplicate performs no update: suspension, assignment and result remain untouched.
			result, err := tx.ExecContext(ctx, `INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at)
 VALUES (?,?,'burnable',?,?,?) ON DUPLICATE KEY UPDATE id=id`, p.HouseholdID, p.ID, date, p.AssignedTo, now.UTC())
			if err != nil {
				return 0, err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return 0, err
			}
			count += n
		}
	}
	return count, tx.Commit()
}
