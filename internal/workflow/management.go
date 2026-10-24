package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"gomi-support/internal/access"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
	"sort"
	"time"
)

type HouseholdInput struct {
	MunicipalityCode     string `json:"municipality_code"`
	Label                string `json:"label"`
	District             string `json:"district"`
	BuildingAddress      string `json:"building_address"`
	AddressVerified      bool   `json:"address_verified"`
	Room                 string `json:"room"`
	CollectionPoint      string `json:"collection_point"`
	WorkNotes            string `json:"work_notes"`
	ContactMethod        string `json:"contact_method"`
	PrivateContact       string `json:"private_contact"`
	NoWasteAction        string `json:"no_waste_action"`
	EligibilityConfirmed bool   `json:"eligibility_confirmed"`
	ExpectedVersion      int    `json:"expected_version"`
}

func (s Store) SaveHousehold(ctx context.Context, actor, id int64, key string, in HouseholdInput, now time.Time) (Receipt, error) {
	if e := access.Municipality(ctx, s.DB, actor, in.MunicipalityCode); e != nil {
		return Receipt{}, e
	}
	if !in.EligibilityConfirmed || !textOK(in.Label, 100, true) || !textOK(in.District, 100, true) || !textOK(in.BuildingAddress, 255, true) || !textOK(in.Room, 100, false) || !textOK(in.CollectionPoint, 255, true) || !textOK(in.WorkNotes, 1000, false) || !textOK(in.PrivateContact, 255, true) || !member(in.ContactMethod, "phone", "in_person", "paper") || !member(in.NoWasteAction, "report_only", "contact_desk") {
		return Receipt{}, invalid("利用決定の確認と、世帯・住所・置き場所・連絡方法を入力してください。")
	}
	return s.idempotent(ctx, actor, "household-save", key, struct {
		ID    int64
		Input HouseholdInput
	}{id, in}, now, func(tx *sql.Tx) (Receipt, error) {
		if e := access.Municipality(ctx, tx, actor, in.MunicipalityCode); e != nil {
			return Receipt{}, e
		}
		var actions []byte
		if e := tx.QueryRowContext(ctx, "SELECT no_waste_actions FROM municipalities WHERE code=?", in.MunicipalityCode).Scan(&actions); e != nil {
			return Receipt{}, e
		}
		var allowed []string
		if e := json.Unmarshal(actions, &allowed); e != nil {
			return Receipt{}, e
		}
		if !member(in.NoWasteAction, allowed...) {
			return Receipt{}, invalid("この区で選択できない未排出時対応です。")
		}
		version := 1
		if id == 0 {
			var e error
			id, e = nextEntityID(ctx, tx, "households")
			if e != nil {
				return Receipt{}, e
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO households(id,label,district,building_address,address_verified,room,collection_point,work_notes,contact_method,private_contact,no_waste_action,municipality_code) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, id, in.Label, in.District, in.BuildingAddress, in.AddressVerified, in.Room, in.CollectionPoint, in.WorkNotes, in.ContactMethod, in.PrivateContact, in.NoWasteAction, in.MunicipalityCode)
			if e != nil {
				return Receipt{}, e
			}

		} else {
			if e := access.Resource(ctx, tx, "households", id); e != nil {
				return Receipt{}, e
			}
			var code string
			if e := tx.QueryRowContext(ctx, "SELECT municipality_code,version FROM households WHERE id=? FOR UPDATE", id).Scan(&code, &version); e != nil {
				return Receipt{}, e
			}
			if code != in.MunicipalityCode {
				return Receipt{}, invalid("所属区の変更はできません。")
			}
			if version != in.ExpectedVersion {
				return Receipt{}, conflict("世帯情報が更新されています。再取得してください。")
			}
			_, e := tx.ExecContext(ctx, `UPDATE households SET label=?,district=?,building_address=?,address_verified=?,room=?,collection_point=?,work_notes=?,contact_method=?,private_contact=?,no_waste_action=?,version=version+1 WHERE id=?`, in.Label, in.District, in.BuildingAddress, in.AddressVerified, in.Room, in.CollectionPoint, in.WorkNotes, in.ContactMethod, in.PrivateContact, in.NoWasteAction, id)
			if e != nil {
				return Receipt{}, e
			}
			version++
		}
		return Receipt{ID: id, Version: version, FetchedAt: now.UTC()}, nil
	})
}

type PlanInput struct {
	HouseholdID     int64                `json:"household_id"`
	WasteType       string               `json:"waste_type"`
	CategoryLabel   string               `json:"category_label"`
	AreaKey         string               `json:"area_key"`
	DatasetID       int64                `json:"municipal_dataset_id"`
	Recurrence      municipal.Recurrence `json:"recurrence"`
	ValidFrom       string               `json:"valid_from"`
	ValidUntil      string               `json:"valid_until_exclusive"`
	AssignedTo      int64                `json:"assigned_to"`
	AgreementNote   string               `json:"agreement_note"`
	AreaEvidence    string               `json:"area_evidence"`
	AreaCheckedOn   string               `json:"area_checked_on"`
	ExpectedVersion int                  `json:"expected_version"`
	PreviewToken    string               `json:"preview_token"`
}
type PlanPreview struct {
	Added     []string `json:"added"`
	Changed   []int64  `json:"changed"`
	Cancelled []int64  `json:"cancelled"`
	Blocked   []int64  `json:"blocked"`
	Token     string   `json:"preview_token"`
}
type planVisit struct {
	ID           int64
	Date, Status string
	Assigned     *int64
	Result       *string
	Related      bool
}

func (s Store) validatePlan(ctx context.Context, tx *sql.Tx, actor, id int64, in PlanInput, now time.Time) ([]planVisit, []string, error) {
	if e := access.Resource(ctx, tx, "households", in.HouseholdID); e != nil {
		return nil, nil, e
	}
	var code string
	if e := tx.QueryRowContext(ctx, "SELECT municipality_code FROM households WHERE id=? FOR UPDATE", in.HouseholdID).Scan(&code); e != nil {
		return nil, nil, e
	}
	if e := access.Municipality(ctx, tx, actor, code); e != nil {
		return nil, nil, e
	}
	if in.AssignedTo < 0 || in.DatasetID < 0 {
		return nil, nil, invalid("担当者・公開資料IDが不正です。")
	}
	if e := in.Recurrence.Validate(); e != nil {
		return nil, nil, invalid(e.Error())
	}
	start, e := municipal.ParseDate(in.ValidFrom)
	if e != nil {
		return nil, nil, invalid(e.Error())
	}
	end, e := municipal.ParseDate(in.ValidUntil)
	if e != nil || !start.Before(end) || end.Sub(start) > 3660*24*time.Hour {
		return nil, nil, invalid("計画期間が不正です。")
	}
	if in.ValidFrom <= today(now) {
		return nil, nil, invalid("計画は明日以降から適用してください。")
	}
	checked, e := municipal.ParseDate(in.AreaCheckedOn)
	if e != nil || checked.After(now) {
		return nil, nil, invalid("地域の確認日を指定してください。")
	}
	if !textOK(in.WasteType, 32, true) || !textOK(in.CategoryLabel, 100, true) || !textOK(in.AreaKey, 200, true) || !textOK(in.AgreementNote, 1000, true) || !textOK(in.AreaEvidence, 1000, true) {
		return nil, nil, invalid("収集区分・地域・確認根拠・合意内容を入力してください。")
	}
	if in.AssignedTo > 0 {
		var n int
		if e = tx.QueryRowContext(ctx, `SELECT 1 FROM accounts a JOIN account_municipalities am ON am.account_id=a.id WHERE a.id=? AND a.role='field' AND a.active=TRUE AND am.municipality_code=? AND am.active=TRUE`, in.AssignedTo, code).Scan(&n); e != nil {
			return nil, nil, invalid("所属区が許可された有効な現場担当者を選んでください。")
		}
	}
	if in.DatasetID > 0 {
		var raw []byte
		var activeID int64
		if e = tx.QueryRowContext(ctx, `SELECT d.document,s.active_dataset_id FROM municipal_datasets d JOIN municipal_sources s ON s.id=d.source_id WHERE d.id=? AND d.status='approved' AND s.review_required=FALSE AND NOT EXISTS(SELECT 1 FROM municipal_datasets pending WHERE pending.source_id=s.id AND pending.status='pending')`, in.DatasetID).Scan(&raw, &activeID); e != nil {
			return nil, nil, invalid("確認済みの公開データを指定してください。")
		}
		var d municipal.Document
		if e = json.Unmarshal(raw, &d); e != nil {
			return nil, nil, e
		}
		rule, ok := d.Find(in.AreaKey, in.WasteType)
		if d.MunicipalityCode != code || !ok || activeID != in.DatasetID || in.ValidFrom < d.ValidFrom || in.ValidFrom >= d.ValidUntil {
			return nil, nil, conflict("地域・収集区分・公開資料の有効期間を再確認してください。")
		}
		if rule.CategoryLabel != in.CategoryLabel {
			return nil, nil, invalid("公式の収集区分名と一致しません。")
		}
	}
	// Dataset=0 is an explicitly documented individual agreement, never a verified public rule.
	if id > 0 {
		var household int64
		var waste string
		var version int
		if e = tx.QueryRowContext(ctx, "SELECT household_id,waste_type,version FROM support_plans WHERE id=? FOR UPDATE", id).Scan(&household, &waste, &version); e != nil {
			return nil, nil, e
		}
		if household != in.HouseholdID || waste != in.WasteType {
			return nil, nil, invalid("計画の世帯・収集区分は変更できません。")
		}
		if version != in.ExpectedVersion {
			return nil, nil, conflict("計画が更新されています。再取得してください。")
		}
	}
	var overlap int
	if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM support_plans WHERE household_id=? AND waste_type=? AND id<>? AND valid_from<? AND valid_until>?", in.HouseholdID, in.WasteType, id, in.ValidUntil, in.ValidFrom).Scan(&overlap); e != nil {
		return nil, nil, e
	}
	if overlap > 0 {
		return nil, nil, conflict("同じ世帯・区分に期間が重複する計画があります。")
	}
	dates, e := schedule.PlanDates(now, schedule.Plan{ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil, Recurrence: &in.Recurrence})
	if e != nil {
		return nil, nil, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT v.id,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),v.schedule_status,v.assigned_to,v.result,
 (EXISTS(SELECT 1 FROM suspensions s WHERE s.visit_id=v.id) OR EXISTS(SELECT 1 FROM visit_reports r WHERE r.visit_id=v.id) OR EXISTS(SELECT 1 FROM followup_cases f WHERE f.visit_id=v.id)) FROM visits v WHERE v.household_id=? AND v.waste_type=? AND v.visit_date>=? ORDER BY v.id FOR UPDATE`, in.HouseholdID, in.WasteType, in.ValidFrom)
	if e != nil {
		return nil, nil, e
	}
	defer rows.Close()
	visits := []planVisit{}
	for rows.Next() {
		var v planVisit
		if e = rows.Scan(&v.ID, &v.Date, &v.Status, &v.Assigned, &v.Result, &v.Related); e != nil {
			return nil, nil, e
		}
		visits = append(visits, v)
	}
	return visits, dates, rows.Err()
}
func preview(in PlanInput, visits []planVisit, dates []string) PlanPreview {
	p := PlanPreview{Added: []string{}, Changed: []int64{}, Cancelled: []int64{}, Blocked: []int64{}}
	seen := map[string]bool{}
	wanted := map[string]bool{}
	for _, d := range dates {
		wanted[d] = true
	}
	for _, v := range visits {
		// Existing farther-future visits must still be evaluated against the full new agreement.
		d, _ := municipal.ParseDate(v.Date)
		keep := v.Date >= in.ValidFrom && v.Date < in.ValidUntil && in.Recurrence.Matches(d)
		changed := false
		if keep {
			seen[v.Date] = true
			assigned := int64(0)
			if v.Assigned != nil {
				assigned = *v.Assigned
			}
			if assigned != in.AssignedTo || v.Status == "cancelled" {
				p.Changed = append(p.Changed, v.ID)
				changed = true
			}
		}
		if !keep && v.Status != "cancelled" {
			p.Cancelled = append(p.Cancelled, v.ID)
			changed = true
		}
		if changed && (v.Related || v.Result != nil || v.Status == "suspended") {
			p.Blocked = append(p.Blocked, v.ID)
		}
	}
	for d := range wanted {
		if !seen[d] {
			p.Added = append(p.Added, d)
		}
	}
	sort.Strings(p.Added)
	in.PreviewToken = ""
	p.Token = hash(struct {
		Input  PlanInput
		Visits []planVisit
		Dates  []string
	}{in, visits, dates})
	return p
}
func (s Store) PreviewPlan(ctx context.Context, actor, id int64, in PlanInput, now time.Time) (PlanPreview, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return PlanPreview{}, e
	}
	defer tx.Rollback()
	visits, dates, e := s.validatePlan(ctx, tx, actor, id, in, now)
	if e != nil {
		return PlanPreview{}, e
	}
	return preview(in, visits, dates), nil
}
func (s Store) SavePlan(ctx context.Context, actor, id int64, key string, in PlanInput, now time.Time) (Receipt, error) {
	if e := access.Resource(ctx, s.DB, "households", in.HouseholdID); e != nil {
		return Receipt{}, e
	}
	_, unlock, e := database.Lock(ctx, s.DB, "visit-generation")
	if e != nil {
		return Receipt{}, e
	}
	defer unlock()
	return s.idempotent(ctx, actor, "plan-save", key, struct {
		ID    int64
		Input PlanInput
	}{id, in}, now, func(tx *sql.Tx) (Receipt, error) {
		visits, dates, e := s.validatePlan(ctx, tx, actor, id, in, now)
		if e != nil {
			return Receipt{}, e
		}
		p := preview(in, visits, dates)
		if in.PreviewToken == "" || in.PreviewToken != p.Token {
			return Receipt{}, conflict("予定が変わりました。変更内容を再確認してください。")
		}
		if len(p.Blocked) > 0 {
			return Receipt{}, conflict(fmt.Sprintf("休止・報告等の関連記録がある訪問は変更できません: %v", p.Blocked))
		}
		var before any
		version := 1
		if id > 0 {
			var raw []byte
			if e = tx.QueryRowContext(ctx, `SELECT JSON_OBJECT('recurrence',recurrence,'weekdays',weekdays,'valid_from',valid_from,'valid_until',valid_until,'assigned_to',assigned_to,'dataset_id',municipal_dataset_id,'agreement_note',agreement_note,'version',version) FROM support_plans WHERE id=?`, id).Scan(&raw); e != nil {
				return Receipt{}, e
			}
			before = string(raw)
			version = in.ExpectedVersion + 1
		}
		recurrence, _ := json.Marshal(in.Recurrence.Canonical())
		weekdays, _ := json.Marshal(in.Recurrence.Weekdays)
		if string(weekdays) == "null" {
			weekdays = []byte("[]")
		}
		var assigned, dataset any
		if in.AssignedTo > 0 {
			assigned = in.AssignedTo
		}
		if in.DatasetID > 0 {
			dataset = in.DatasetID
		}
		if id == 0 {
			id, e = nextEntityID(ctx, tx, "support_plans")
			if e != nil {
				return Receipt{}, e
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO support_plans(id,household_id,waste_type,weekdays,valid_from,valid_until,assigned_to,confirmed_dataset_id,recurrence,municipal_dataset_id,area_key,category_label,agreement_note,area_evidence,area_checked_on) VALUES(?,?,?,?,?,?,?,NULL,?,?,?,?,?,?,?)`, id, in.HouseholdID, in.WasteType, string(weekdays), in.ValidFrom, in.ValidUntil, assigned, string(recurrence), dataset, in.AreaKey, in.CategoryLabel, in.AgreementNote, in.AreaEvidence, in.AreaCheckedOn)
			if e != nil {
				return Receipt{}, e
			}

		} else {
			_, e = tx.ExecContext(ctx, `UPDATE support_plans SET weekdays=?,valid_from=?,valid_until=?,assigned_to=?,recurrence=?,municipal_dataset_id=?,area_key=?,category_label=?,agreement_note=?,area_evidence=?,area_checked_on=?,version=version+1 WHERE id=?`, string(weekdays), in.ValidFrom, in.ValidUntil, assigned, string(recurrence), dataset, in.AreaKey, in.CategoryLabel, in.AgreementNote, in.AreaEvidence, in.AreaCheckedOn, id)
			if e != nil {
				return Receipt{}, e
			}
		}
		for _, visit := range p.Cancelled {
			if _, e = tx.ExecContext(ctx, "UPDATE visits SET schedule_status='cancelled' WHERE id=?", visit); e != nil {
				return Receipt{}, e
			}
		}
		for _, visit := range p.Changed {
			if _, e = tx.ExecContext(ctx, "UPDATE visits SET assigned_to=?,schedule_status='scheduled',plan_id=? WHERE id=?", assigned, id, visit); e != nil {
				return Receipt{}, e
			}
		}
		for _, date := range p.Added {
			if _, e = tx.ExecContext(ctx, `INSERT INTO visits(household_id,plan_id,waste_type,visit_date,assigned_to,created_at) VALUES(?,?,?,?,?,?)`, in.HouseholdID, id, in.WasteType, date, assigned, now.UTC()); e != nil {
				return Receipt{}, e
			}
		}
		after, _ := json.Marshal(in)
		if _, e = tx.ExecContext(ctx, "INSERT INTO plan_revisions(plan_id,actor_id,effective_from,before_json,after_json,recorded_at) VALUES(?,?,?,?,?,?)", id, actor, in.ValidFrom, before, string(after), now.UTC()); e != nil {
			return Receipt{}, e
		}
		return Receipt{ID: id, Version: version, FetchedAt: now.UTC()}, nil
	})
}

func nextEntityID(ctx context.Context, tx *sql.Tx, table string) (int64, error) {
	if table != "households" && table != "support_plans" {
		return 0, fmt.Errorf("invalid sequence")
	}
	var next, max int64
	if e := tx.QueryRowContext(ctx, "SELECT next_id FROM entity_sequences WHERE name=? FOR UPDATE", table).Scan(&next); e != nil {
		return 0, e
	}
	if e := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0)+1 FROM "+table).Scan(&max); e != nil {
		return 0, e
	}
	if max > next {
		next = max
	}
	_, e := tx.ExecContext(ctx, "UPDATE entity_sequences SET next_id=? WHERE name=?", next+1, table)
	return next, e
}
