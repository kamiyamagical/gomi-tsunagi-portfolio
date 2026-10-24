package schedule

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"gomi-support/internal/access"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
)

var Tokyo = time.FixedZone("Asia/Tokyo", 9*60*60)

type Plan struct {
	MunicipalityCode   string                `json:"municipality_code"`
	WasteType          string                `json:"waste_type"`
	CategoryLabel      string                `json:"category_label"`
	AreaKey            string                `json:"area_key"`
	Recurrence         *municipal.Recurrence `json:"recurrence"`
	MunicipalDatasetID *int64                `json:"municipal_dataset_id"`
	PublicStatus       string                `json:"public_status"`
	Version            int                   `json:"version"`
	AgreementNote      string                `json:"agreement_note"`

	ConfirmedWeekdays []int   `json:"confirmed_public_weekdays"`
	CurrentWeekdays   []int   `json:"current_public_weekdays"`
	ID                int64   `json:"id"`
	HouseholdID       int64   `json:"household_id"`
	Label             string  `json:"label"`
	District          string  `json:"district"`
	Weekdays          []int   `json:"agreed_weekdays"`
	ValidFrom         string  `json:"valid_from"`
	ValidUntil        string  `json:"valid_until_exclusive"`
	AssignedName      *string `json:"assigned_name"`
	AssignedTo        *int64  `json:"assigned_to"`
	NeedsReview       bool    `json:"needs_review"`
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
	return s.plans(ctx, 0)
}

// HouseholdPlans keeps the same scope and comparison rules as the full list.
func (s Store) HouseholdPlans(ctx context.Context, householdID int64) ([]Plan, error) {
	if householdID <= 0 {
		return []Plan{}, nil
	}
	return s.plans(ctx, householdID)
}

func (s Store) plans(ctx context.Context, householdID int64) ([]Plan, error) {
	predicate, args := access.Scope(ctx, "h")
	if householdID > 0 {
		predicate += " AND p.household_id=?"
		args = append(args, householdID)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id,p.household_id,h.label,h.district,p.weekdays,
 DATE_FORMAT(p.valid_from,'%Y-%m-%d'),DATE_FORMAT(p.valid_until,'%Y-%m-%d'),p.assigned_to,a.display_name,
 h.municipality_code,p.waste_type,p.category_label,p.area_key,p.recurrence,p.municipal_dataset_id,p.version,p.agreement_note,p.confirmed_dataset_id
 FROM support_plans p JOIN households h ON h.id=p.household_id LEFT JOIN accounts a ON a.id=p.assigned_to WHERE `+predicate+` ORDER BY p.id`, args...)
	if err != nil {
		return nil, err
	}
	out := []Plan{}
	legacy := map[int64]*int64{}
	for rows.Next() {
		var p Plan
		var days, rec []byte
		var old *int64
		if err = rows.Scan(&p.ID, &p.HouseholdID, &p.Label, &p.District, &days, &p.ValidFrom, &p.ValidUntil, &p.AssignedTo, &p.AssignedName, &p.MunicipalityCode, &p.WasteType, &p.CategoryLabel, &p.AreaKey, &rec, &p.MunicipalDatasetID, &p.Version, &p.AgreementNote, &old); err != nil {
			rows.Close()
			return nil, err
		}
		if err = json.Unmarshal(days, &p.Weekdays); err != nil {
			rows.Close()
			return nil, err
		}
		if len(rec) > 0 {
			if err = json.Unmarshal(rec, &p.Recurrence); err != nil {
				rows.Close()
				return nil, err
			}
		}
		p.ConfirmedWeekdays = []int{}
		p.CurrentWeekdays = []int{}
		p.PublicStatus = "unverified"
		out = append(out, p)
		legacy[p.ID] = old
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	// These caches live only for this read, so a later request sees fresh source data.
	type documentResult struct {
		value municipal.Document
		err   error
	}
	documents := map[int64]documentResult{}
	document := func(id int64) (municipal.Document, error) {
		if r, ok := documents[id]; ok {
			return r.value, r.err
		}
		value, err := (municipal.Store{DB: s.DB}).Document(ctx, id)
		documents[id] = documentResult{value, err}
		return value, err
	}
	type sourceResult struct {
		id     int64
		review bool
		err    error
	}
	sources := map[string]sourceResult{}
	source := func(id string) sourceResult {
		if r, ok := sources[id]; ok {
			return r
		}
		var r sourceResult
		r.err = s.DB.QueryRowContext(ctx, "SELECT active_dataset_id,review_required OR EXISTS(SELECT 1 FROM municipal_datasets d WHERE d.source_id=municipal_sources.id AND d.status='pending') FROM municipal_sources WHERE id=?", id).Scan(&r.id, &r.review)
		sources[id] = r
		return r
	}
	for i := range out {
		p := &out[i]
		if p.MunicipalDatasetID != nil {
			old, e := document(*p.MunicipalDatasetID)
			if e != nil {
				p.NeedsReview = true
				continue
			}
			currentSource := source(old.SourceID)
			e = currentSource.err
			if e != nil {
				p.NeedsReview = true
				continue
			}
			current, e := document(currentSource.id)
			if e != nil {
				return nil, e
			}
			before, ok1 := old.Find(p.AreaKey, p.WasteType)
			after, ok2 := current.Find(p.AreaKey, p.WasteType)
			p.NeedsReview = !ok1 || !ok2
			p.PublicStatus = "verified"
			if ok1 {
				p.ConfirmedWeekdays = before.Schedule.Weekdays
			}
			if ok2 {
				p.CurrentWeekdays = after.Schedule.Weekdays
			}
			if ok1 && ok2 {
				a, _ := json.Marshal(before.Schedule.Canonical())
				b, _ := json.Marshal(after.Schedule.Canonical())
				p.NeedsReview = string(a) != string(b) || before.ScopeNote != after.ScopeNote || before.CategoryLabel != after.CategoryLabel
			}
			today := time.Now().In(Tokyo).Format(time.DateOnly)
			if current.PeriodStatus == "not_stated" {
				p.PublicStatus = "period_unknown"
				p.NeedsReview = true
			} else if today < current.ValidFrom || today >= current.ValidUntil {
				p.PublicStatus = "out_of_period"
				p.NeedsReview = true
			}
			if currentSource.review {
				p.NeedsReview = true
				p.PublicStatus = "review_required"
			}
			if !ok2 {
				p.PublicStatus = "missing_rule"
			}
		} else if legacy[p.ID] != nil {
			var before, after []byte
			e := s.DB.QueryRowContext(ctx, `SELECT old.weekdays,current_rule.weekdays FROM collection_rules old JOIN calendar_datasets active ON active.active_slot=1 JOIN collection_rules current_rule ON current_rule.dataset_id=active.id AND current_rule.district=old.district AND current_rule.waste_type=old.waste_type WHERE old.dataset_id=? AND old.district=? AND old.waste_type=? LIMIT 1`, *legacy[p.ID], p.District, p.WasteType).Scan(&before, &after)
			if e == nil {
				if e = json.Unmarshal(before, &p.ConfirmedWeekdays); e != nil {
					return nil, e
				}
				if e = json.Unmarshal(after, &p.CurrentWeekdays); e != nil {
					return nil, e
				}
				p.NeedsReview = string(before) != string(after)
				p.PublicStatus = "legacy"
			} else if e == sql.ErrNoRows {
				p.NeedsReview = true
			} else {
				return nil, e
			}
		}
	}
	return out, nil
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
	rows, err := tx.QueryContext(ctx, `SELECT id,household_id,weekdays,DATE_FORMAT(valid_from,'%Y-%m-%d'),DATE_FORMAT(valid_until,'%Y-%m-%d'),assigned_to,waste_type,recurrence FROM support_plans ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var plans []Plan
	for rows.Next() {
		var p Plan
		var days, rec []byte
		if err = rows.Scan(&p.ID, &p.HouseholdID, &days, &p.ValidFrom, &p.ValidUntil, &p.AssignedTo, &p.WasteType, &rec); err != nil {
			rows.Close()
			return 0, err
		}
		if err = json.Unmarshal(days, &p.Weekdays); err != nil {
			rows.Close()
			return 0, err
		}
		if len(rec) > 0 {
			if err = json.Unmarshal(rec, &p.Recurrence); err != nil {
				rows.Close()
				return 0, err
			}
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
		dates, err := PlanDates(now, p)

		if err != nil {
			return 0, err
		}
		for _, date := range dates {
			// A duplicate performs no update: suspension, assignment and result remain untouched.
			result, err := tx.ExecContext(ctx, `INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at)
 VALUES (?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, p.HouseholdID, p.ID, p.WasteType, date, p.AssignedTo, now.UTC())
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

func PlanDates(now time.Time, p Plan) ([]string, error) {
	if p.Recurrence == nil {
		return Dates(now, p.Weekdays, p.ValidFrom, p.ValidUntil)
	}
	start := now.In(Tokyo).Format(time.DateOnly)
	end := now.In(Tokyo).AddDate(0, 0, 28).Format(time.DateOnly)
	if p.ValidFrom > start {
		start = p.ValidFrom
	}
	if p.ValidUntil < end {
		end = p.ValidUntil
	}
	if start >= end {
		return []string{}, nil
	}
	return p.Recurrence.Between(start, end)
}
