package views

import (
	"context"
	"database/sql"
	"gomi-support/internal/access"
	"gomi-support/internal/schedule"
	"net/url"
	"strings"
	"time"
)

type Store struct{ DB *sql.DB }
type HouseholdSummary struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}
type WorkInfo struct {
	BuildingAddress string  `json:"building_address"`
	Room            string  `json:"room"`
	CollectionPoint string  `json:"collection_point"`
	WorkNotes       string  `json:"work_notes"`
	NoWasteAction   string  `json:"no_waste_action"`
	MapURL          *string `json:"map_url"`
}
type DeskHousehold struct {
	MunicipalityCode string `json:"municipality_code"`
	Version          int    `json:"version"`
	AddressVerified  bool   `json:"address_verified"`
	HouseholdSummary
	WorkInfo
	District       string          `json:"district"`
	ContactMethod  string          `json:"contact_method"`
	PrivateContact string          `json:"private_contact"`
	Plans          []schedule.Plan `json:"plans"`
}
type PublicVisit struct {
	SuspensionStatus *string    `json:"suspension_status"`
	FollowupStatus   *string    `json:"followup_status"`
	Mismatch         bool       `json:"schedule_report_mismatch"`
	PerformedAt      *time.Time `json:"performed_at"`
	ID               int64      `json:"id"`
	HouseholdID      int64      `json:"household_id"`
	Label            string     `json:"label"`
	Date             string     `json:"visit_date"`
	CategoryLabel    string     `json:"category_label"`
	WasteType        string     `json:"waste_type"`
	Status           string     `json:"schedule_status"`
	Result           *string    `json:"result"`
}
type FieldVisit struct {
	Report *ReportView `json:"report"`
	PublicVisit
	WorkInfo
}
type DeskVisit struct {
	Report         *ReportView `json:"report"`
	PendingIDs     []int64     `json:"pending_suspension_ids"`
	UndeliveredIDs []int64     `json:"undelivered_suspension_ids"`
	PublicVisit
	AssignedName *string `json:"assigned_name"`
	AssignedTo   *int64  `json:"assigned_to"`
	Unreported   bool    `json:"unreported"`
}
type Portal struct {
	CalendarVisits []PublicVisit `json:"calendar_visits"`
	Pending        []PublicVisit `json:"pending"`
	HouseholdSummary
	NextVisits []PublicVisit `json:"next_visits"`
	Next       *PublicVisit  `json:"next_visit"`
	Suspended  []PublicVisit `json:"suspended"`
	Recent     []PublicVisit `json:"recent"`
	Contact    string        `json:"desk_contact"`
}

func (s Store) Households(ctx context.Context, accountID int64, portal bool, q string) ([]HouseholdSummary, error) {
	query := "SELECT h.id,h.label FROM households h WHERE h.label LIKE ?"
	args := []any{"%" + q + "%"}
	predicate, scopeArgs := access.Scope(ctx, "h")
	query += " AND " + predicate
	args = append(args, scopeArgs...)
	if portal {
		query += " AND EXISTS (SELECT 1 FROM household_access_grants g WHERE g.household_id=h.id AND g.account_id=? AND g.active=TRUE AND g.revoked_at IS NULL)"
		args = append(args, accountID)
	}
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY h.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HouseholdSummary{}
	for rows.Next() {
		var h HouseholdSummary
		if err = rows.Scan(&h.ID, &h.Label); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
func mapLink(address string, verified bool) *string {
	if !verified || strings.TrimSpace(address) == "" {
		return nil
	}
	link := "https://www.google.com/maps/search/?api=1&query=" + url.QueryEscape(address)
	return &link
}
func (s Store) Household(ctx context.Context, id int64) (DeskHousehold, error) {
	var h DeskHousehold
	if e := access.Resource(ctx, s.DB, "households", id); e != nil {
		return h, e
	}
	var verified bool
	err := s.DB.QueryRowContext(ctx, `SELECT id,label,district,building_address,room,collection_point,work_notes,no_waste_action,address_verified,contact_method,private_contact,municipality_code,version FROM households WHERE id=?`, id).Scan(&h.ID, &h.Label, &h.District, &h.BuildingAddress, &h.Room, &h.CollectionPoint, &h.WorkNotes, &h.NoWasteAction, &verified, &h.ContactMethod, &h.PrivateContact, &h.MunicipalityCode, &h.Version)
	if err != nil {
		return h, err
	}
	h.AddressVerified = verified
	h.MapURL = mapLink(h.BuildingAddress, verified)
	h.Plans, err = (schedule.Store{DB: s.DB}).HouseholdPlans(ctx, id)
	if err != nil {
		return h, err
	}
	return h, nil
}

type VisitFilter struct {
	Month           string
	Date            string
	ID, HouseholdID int64
	Waiting         string
}

func (s Store) Visits(ctx context.Context, role string, accountID int64, f VisitFilter, now time.Time) (any, error) {
	return s.visitSnapshot(ctx, func(q queryer) (any, error) {
		return readVisits(ctx, q, role, accountID, f, now)
	})
}

func (s Store) visitSnapshot(ctx context.Context, read func(queryer) (any, error)) (any, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out, err := read(tx)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func readVisits(ctx context.Context, q queryer, role string, accountID int64, f VisitFilter, now time.Time) (any, error) {
	query := `SELECT v.id,v.household_id,h.label,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),v.waste_type,v.schedule_status,v.result,v.performed_at,
 v.assigned_to,a.display_name,h.building_address,h.room,h.collection_point,h.work_notes,h.no_waste_action,h.address_verified,p.category_label
 FROM visits v JOIN support_plans p ON p.id=v.plan_id JOIN households h ON h.id=v.household_id LEFT JOIN accounts a ON a.id=v.assigned_to WHERE 1=1`
	predicate, args := access.Scope(ctx, "h")
	query += " AND " + predicate
	if f.Date != "" {
		query += " AND v.visit_date=?"
		args = append(args, f.Date)
	}
	if f.Month != "" {
		start, _ := time.Parse("2006-01", f.Month)
		query += " AND v.visit_date>=? AND v.visit_date<?"
		args = append(args, start.Format(time.DateOnly), start.AddDate(0, 1, 0).Format(time.DateOnly))
	}
	if role == "field" {
		query += " AND v.assigned_to=?"
		args = append(args, accountID)
	}
	if f.ID > 0 {
		query += " AND v.id=?"
		args = append(args, f.ID)
	}
	if f.HouseholdID > 0 {
		query += " AND v.household_id=?"
		args = append(args, f.HouseholdID)
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY v.visit_date,v.id", args...)
	if err != nil {
		return nil, err
	}
	field := []FieldVisit{}
	desk := []DeskVisit{}
	for rows.Next() {
		var v PublicVisit
		var work WorkInfo
		var assigned *int64
		var assignedName *string
		var verified bool
		if err = rows.Scan(&v.ID, &v.HouseholdID, &v.Label, &v.Date, &v.WasteType, &v.Status, &v.Result, &v.PerformedAt, &assigned, &assignedName, &work.BuildingAddress, &work.Room, &work.CollectionPoint, &work.WorkNotes, &work.NoWasteAction, &verified, &v.CategoryLabel); err != nil {
			rows.Close()
			return nil, err
		}
		if role == "field" {
			work.MapURL = mapLink(work.BuildingAddress, verified)
			field = append(field, FieldVisit{PublicVisit: v, WorkInfo: work})
		} else {
			desk = append(desk, DeskVisit{PublicVisit: v, AssignedTo: assigned, AssignedName: assignedName, Unreported: v.Date <= now.In(schedule.Tokyo).Format(time.DateOnly) && v.Status == "scheduled" && v.Result == nil})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if f.ID > 0 && len(field)+len(desk) == 0 {
		return nil, sql.ErrNoRows
	}
	if role == "field" {
		for i := range field {
			if _, _, err = metadata(ctx, q, &field[i].PublicVisit); err != nil {
				return nil, err
			}
			field[i].Report, err = report(ctx, q, field[i].ID, accountID)
			if err != nil {
				return nil, err
			}
		}
		return field, nil
	}
	filtered := []DeskVisit{}
	for i := range desk {
		desk[i].PendingIDs, desk[i].UndeliveredIDs, err = metadata(ctx, q, &desk[i].PublicVisit)
		if err != nil {
			return nil, err
		}
		desk[i].Report, err = report(ctx, q, desk[i].ID, 0)
		if err != nil {
			return nil, err
		}
		if f.Waiting == "pending" && len(desk[i].PendingIDs) == 0 {
			continue
		}
		if f.Waiting == "undelivered" && len(desk[i].UndeliveredIDs) == 0 {
			continue
		}
		filtered = append(filtered, desk[i])
	}
	return filtered, nil
}
func (s Store) Portal(ctx context.Context, accountID, id int64, now time.Time) (Portal, error) {
	var p Portal
	p.CalendarVisits = []PublicVisit{}
	p.NextVisits = []PublicVisit{}
	p.Recent = []PublicVisit{}
	p.Pending = []PublicVisit{}
	p.Suspended = []PublicVisit{}
	p.Contact = "ご相談は、事前に案内された窓口へご連絡ください。"
	// Read grant and records in one snapshot. No mutation occurs while viewing.
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT h.id,h.label,m.desk_contact FROM households h JOIN municipalities m ON m.code=h.municipality_code JOIN household_access_grants g ON g.household_id=h.id WHERE h.id=? AND g.account_id=? AND g.active=TRUE AND g.revoked_at IS NULL`, id, accountID).Scan(&p.ID, &p.Label, &p.Contact)
	if err != nil {
		return p, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT v.id,v.household_id,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),v.waste_type,v.schedule_status,v.result,v.performed_at,p.category_label FROM visits v JOIN support_plans p ON p.id=v.plan_id WHERE v.household_id=? ORDER BY v.visit_date DESC,v.id DESC`, id)
	if err != nil {
		return p, err
	}
	today := now.In(schedule.Tokyo).Format(time.DateOnly)
	all := []PublicVisit{}
	for rows.Next() {
		var v PublicVisit
		v.Label = p.Label
		if err = rows.Scan(&v.ID, &v.HouseholdID, &v.Date, &v.WasteType, &v.Status, &v.Result, &v.PerformedAt, &v.CategoryLabel); err != nil {
			rows.Close()
			return p, err
		}
		all = append(all, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return p, err
	}
	for _, v := range all {
		if _, _, err = metadata(ctx, tx, &v); err != nil {
			return p, err
		}
		p.CalendarVisits = append(p.CalendarVisits, v)
		if v.Date >= today && v.Status == "scheduled" && v.Result == nil {
			copy := v
			p.Next = &copy
		}
		if v.Date >= today && v.Status == "suspended" {
			p.Suspended = append(p.Suspended, v)
		}
		if v.SuspensionStatus != nil && *v.SuspensionStatus == "pending" {
			p.Pending = append(p.Pending, v)
		}
		if v.Date <= today && len(p.Recent) < 10 {
			p.Recent = append(p.Recent, v)
		}
	}
	if p.Next != nil {
		for _, v := range all {
			if v.Date == p.Next.Date && v.Status == "scheduled" && v.Result == nil {
				p.NextVisits = append(p.NextVisits, v)
			}
		}
	}
	return p, tx.Commit()
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type ReportView struct {
	Result          string     `json:"result"`
	PerformedAt     *time.Time `json:"performed_at"`
	Reason          string     `json:"reason"`
	Note            string     `json:"note"`
	RequestFollowup bool       `json:"request_followup"`
	ReportedAt      time.Time  `json:"reported_at"`
}

func report(ctx context.Context, q queryer, id, actor int64) (*ReportView, error) {
	query := "SELECT result,performed_at,reason,note,request_followup,reported_at FROM visit_reports WHERE visit_id=?"
	args := []any{id}
	if actor > 0 {
		query += " AND reported_by=?"
		args = append(args, actor)
	}
	var r ReportView
	err := q.QueryRowContext(ctx, query, args...).Scan(&r.Result, &r.PerformedAt, &r.Reason, &r.Note, &r.RequestFollowup, &r.ReportedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &r, err
}
func metadata(ctx context.Context, q queryer, v *PublicVisit) ([]int64, []int64, error) {
	pending, undelivered := []int64{}, []int64{}
	rows, err := q.QueryContext(ctx, `SELECT s.id,s.status,EXISTS(SELECT 1 FROM notice_records n WHERE n.suspension_id=s.id AND n.outcome='delivered') FROM suspensions s WHERE s.visit_id=? ORDER BY s.id DESC`, v.ID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id int64
		var status string
		var delivered bool
		if err = rows.Scan(&id, &status, &delivered); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if v.SuspensionStatus == nil {
			copy := status
			v.SuspensionStatus = &copy
		}
		if status == "pending" {
			pending = append(pending, id)
		} else if !delivered {
			undelivered = append(undelivered, id)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	v.Mismatch = v.Status == "suspended" && v.Result != nil && *v.Result != "not_visited"
	var status string
	err = q.QueryRowContext(ctx, "SELECT status FROM followup_cases WHERE visit_id=?", v.ID).Scan(&status)
	if err == nil {
		v.FollowupStatus = &status
	} else if err != sql.ErrNoRows {
		return nil, nil, err
	}
	return pending, undelivered, nil
}
