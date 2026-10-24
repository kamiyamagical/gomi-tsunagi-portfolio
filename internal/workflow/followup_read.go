package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"gomi-support/internal/access"
	"sort"
	"time"
)

type Case struct {
	CaseState
	ID                      int64       `json:"id"`
	VisitID                 int64       `json:"visit_id"`
	HouseholdID             int64       `json:"household_id"`
	Label                   string      `json:"label"`
	VisitDate               string      `json:"visit_date"`
	Requested               bool        `json:"requested"`
	Mismatch                bool        `json:"schedule_report_mismatch"`
	Version                 int         `json:"version"`
	Result                  string      `json:"result"`
	Reason                  string      `json:"reason"`
	Note                    string      `json:"note"`
	OtherOpenIDs            []int64     `json:"other_open_ids"`
	CreatedAt               time.Time   `json:"created_at"`
	UpdatedAt               *time.Time  `json:"updated_at"`
	MunicipalityCode        string      `json:"municipality_code"`
	OwnerAvailable          bool        `json:"owner_available"`
	HandoverTargetAvailable bool        `json:"handover_target_available"`
	IsOverdue               bool        `json:"is_overdue"`
	AllowedActions          []string    `json:"allowed_actions"`
	Events                  []CaseEvent `json:"events,omitempty"`
}
type CaseEvent struct {
	ID          int64           `json:"id"`
	CaseVersion int             `json:"case_version"`
	EventType   string          `json:"event_type"`
	ActorID     int64           `json:"actor_id"`
	ActorName   string          `json:"actor_name"`
	RecordedAt  time.Time       `json:"recorded_at"`
	Note        string          `json:"note"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
}
type CaseAssignee struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func caseActions(c Case, actor int64) []string {
	out := []string{}
	if c.Status != "open" {
		return out
	}
	if c.OwnerID == nil {
		return []string{"claim", "close"}
	}
	if *c.OwnerID == actor {
		out = append(out, "progress")
		if c.HandoverTo == nil {
			out = append(out, "handover", "close")
		} else {
			out = append(out, "cancel")
		}
	} else {
		out = append(out, "takeover")
	}
	if c.HandoverTo != nil && *c.HandoverTo == actor && c.HandoverTargetAvailable {
		out = append(out, "accept", "decline")
	}
	return out
}
func (s Store) readCases(ctx context.Context, tx *sql.Tx, now time.Time, id int64) ([]Case, error) {
	predicate, args := access.Scope(ctx, "h")
	if id > 0 {
		predicate += " AND c.id=?"
		args = append(args, id)
	}
	rows, e := tx.QueryContext(ctx, `SELECT c.id,c.visit_id,v.household_id,h.label,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),c.requested,c.schedule_report_mismatch,c.version,r.result,r.reason,r.note,c.created_at,c.updated_at,h.municipality_code,
 c.status,c.owner_id,COALESCE(o.display_name,''),c.owner_since,c.next_action,c.due_at,
 c.handover_to,COALESCE(target.display_name,''),c.handover_requested_by,c.handover_requested_at,c.handover_reason,c.resolution,c.closed_at,c.closed_by,
 EXISTS(SELECT 1 FROM account_municipalities am WHERE am.account_id=o.id AND am.municipality_code=h.municipality_code AND am.active=TRUE AND o.active=TRUE AND o.role='desk'),
 EXISTS(SELECT 1 FROM account_municipalities am WHERE am.account_id=target.id AND am.municipality_code=h.municipality_code AND am.active=TRUE AND target.active=TRUE AND target.role='desk')
 FROM followup_cases c LEFT JOIN accounts o ON o.id=c.owner_id LEFT JOIN accounts target ON target.id=c.handover_to JOIN visits v ON v.id=c.visit_id JOIN households h ON h.id=v.household_id JOIN visit_reports r ON r.visit_id=v.id WHERE `+predicate+` ORDER BY c.created_at,c.id`, args...)
	if e != nil {
		return nil, e
	}
	out := []Case{}
	for rows.Next() {
		var c Case
		c.OtherOpenIDs = []int64{}
		if e = rows.Scan(&c.ID, &c.VisitID, &c.HouseholdID, &c.Label, &c.VisitDate, &c.Requested, &c.Mismatch, &c.Version, &c.Result, &c.Reason, &c.Note, &c.CreatedAt, &c.UpdatedAt, &c.MunicipalityCode,
			&c.Status, &c.OwnerID, &c.OwnerName, &c.OwnerSince, &c.NextAction, &c.DueAt,
			&c.HandoverTo, &c.HandoverName, &c.HandoverRequestedBy, &c.HandoverRequestedAt, &c.HandoverReason, &c.Resolution, &c.ClosedAt, &c.ClosedBy,
			&c.OwnerAvailable, &c.HandoverTargetAvailable); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, c)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	actor, _ := access.Actor(ctx)
	for i := range out {
		c := &out[i]
		c.IsOverdue = c.Status == "open" && c.DueAt != nil && !c.DueAt.After(now)
		c.AllowedActions = caseActions(*c, actor.ID)
	}
	// Preserve creation order while avoiding comparisons with unrelated households.
	openByHousehold := map[int64][]int64{}
	for _, c := range out {
		if c.Status == "open" {
			openByHousehold[c.HouseholdID] = append(openByHousehold[c.HouseholdID], c.ID)
		}
	}
	for i := range out {
		for _, otherID := range openByHousehold[out[i].HouseholdID] {
			if otherID != out[i].ID {
				out[i].OtherOpenIDs = append(out[i].OtherOpenIDs, otherID)
			}
		}
	}
	return out, nil
}
func (s Store) CaseList(ctx context.Context, status, queue string, now time.Time) ([]Case, map[string]int, error) {
	if queue == "" {
		queue = "all"
	}
	if !member(status, "open", "closed") || !member(queue, "all", "unassigned", "mine", "incoming", "overdue", "needs_reassignment") || (status == "closed" && queue != "all") {
		return nil, nil, invalid("案件の表示条件を確認してください。")
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, nil, e
	}
	defer tx.Rollback()
	all, e := s.readCases(ctx, tx, now, 0)
	if e != nil {
		return nil, nil, e
	}
	actor, _ := access.Actor(ctx)
	counts := map[string]int{"all": 0, "unassigned": 0, "mine": 0, "incoming": 0, "overdue": 0, "needs_reassignment": 0}
	out := []Case{}
	for _, c := range all {
		matches := map[string]bool{"all": true, "unassigned": c.OwnerID == nil, "mine": c.OwnerID != nil && *c.OwnerID == actor.ID, "incoming": c.HandoverTo != nil && *c.HandoverTo == actor.ID, "overdue": c.IsOverdue, "needs_reassignment": c.OwnerID != nil && !c.OwnerAvailable}
		if c.Status == "open" {
			for k, v := range matches {
				if v {
					counts[k]++
				}
			}
		}
		if c.Status == status && matches[queue] {
			out = append(out, c)
		}
	}
	if queue == "overdue" {
		sort.SliceStable(out, func(i, j int) bool { return out[i].DueAt.Before(*out[j].DueAt) })
	}
	return out, counts, tx.Commit()
}
func (s Store) Cases(ctx context.Context, status string) ([]Case, error) {
	out, _, e := s.CaseList(ctx, status, "all", time.Now())
	return out, e
}
func (s Store) CaseDetail(ctx context.Context, id int64, now time.Time) (Case, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return Case{}, e
	}
	defer tx.Rollback()
	if e = access.Resource(ctx, tx, "followup-cases", id); e != nil {
		return Case{}, e
	}
	all, e := s.readCases(ctx, tx, now, id)
	if e != nil {
		return Case{}, e
	}
	if len(all) == 0 {
		return Case{}, sql.ErrNoRows
	}
	c := all[0]
	// The detail only needs IDs of other open cases in this authorized household.
	related, e := tx.QueryContext(ctx, `SELECT other.id FROM followup_cases other JOIN visits v ON v.id=other.visit_id JOIN visit_reports r ON r.visit_id=v.id WHERE v.household_id=? AND other.status='open' AND other.id<>? ORDER BY other.created_at,other.id`, c.HouseholdID, id)
	if e != nil {
		return c, e
	}
	for related.Next() {
		var other int64
		if e = related.Scan(&other); e != nil {
			related.Close()
			return c, e
		}
		c.OtherOpenIDs = append(c.OtherOpenIDs, other)
	}
	e = related.Err()
	related.Close()
	if e != nil {
		return c, e
	}
	c.Events = []CaseEvent{}
	rows, e := tx.QueryContext(ctx, `SELECT id,case_version,event_type,actor_id,actor_name,recorded_at,note,before_json,after_json FROM followup_case_events WHERE case_id=? ORDER BY case_version,id`, id)
	if e != nil {
		return c, e
	}
	for rows.Next() {
		var v CaseEvent
		if e = rows.Scan(&v.ID, &v.CaseVersion, &v.EventType, &v.ActorID, &v.ActorName, &v.RecordedAt, &v.Note, &v.Before, &v.After); e != nil {
			rows.Close()
			return c, e
		}
		c.Events = append(c.Events, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return c, e
	}
	return c, tx.Commit()
}
func (s Store) CaseAssignees(ctx context.Context, id int64) ([]CaseAssignee, error) {
	if e := access.Resource(ctx, s.DB, "followup-cases", id); e != nil {
		return nil, e
	}
	actor, _ := access.Actor(ctx)
	rows, e := s.DB.QueryContext(ctx, `SELECT a.id,a.display_name FROM accounts a JOIN account_municipalities am ON am.account_id=a.id JOIN households h ON h.municipality_code=am.municipality_code JOIN visits v ON v.household_id=h.id JOIN followup_cases c ON c.visit_id=v.id WHERE c.id=? AND a.active=TRUE AND a.role='desk' AND am.active=TRUE AND a.id<>? ORDER BY a.display_name,a.id`, id, actor.ID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []CaseAssignee{}
	for rows.Next() {
		var a CaseAssignee
		if e = rows.Scan(&a.ID, &a.Name); e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
