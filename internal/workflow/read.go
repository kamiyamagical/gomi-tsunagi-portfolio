package workflow

import (
	"context"
	"database/sql"
	"gomi-support/internal/access"
	"time"
)

type Notice struct {
	ID                int64     `json:"id"`
	Recipient         string    `json:"recipient"`
	Method            string    `json:"method"`
	Outcome           string    `json:"outcome"`
	DeliveryConfirmed bool      `json:"delivery_confirmed"`
	ContactedAt       time.Time `json:"contacted_at"`
	RecordedBy        int64     `json:"recorded_by"`
}
type Suspension struct {
	ID              int64      `json:"id"`
	VisitID         int64      `json:"visit_id"`
	HouseholdID     int64      `json:"household_id"`
	Label           string     `json:"label"`
	VisitDate       string     `json:"visit_date"`
	RequesterType   string     `json:"requester_type"`
	RequesterName   string     `json:"requester_name"`
	ReceivedMethod  string     `json:"received_method"`
	ReceivedAt      time.Time  `json:"received_at"`
	ReceivedBy      int64      `json:"received_by"`
	Status          string     `json:"status"`
	Version         int        `json:"version"`
	EvidenceType    string     `json:"evidence_type"`
	EvidenceNote    string     `json:"evidence_note"`
	RejectionReason string     `json:"rejection_reason"`
	DecidedAt       *time.Time `json:"decided_at"`
	DecidedBy       *int64     `json:"decided_by"`
	Notices         []Notice   `json:"notices"`
}

func (s Store) Suspension(ctx context.Context, id int64) (Suspension, error) {
	if e := access.Resource(ctx, s.DB, "suspensions", id); e != nil {
		return Suspension{}, e
	}
	var out Suspension
	out.Notices = []Notice{}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT s.id,s.visit_id,v.household_id,h.label,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),s.requester_type,s.requester_name,s.received_method,s.received_at,s.received_by,s.status,s.version,s.evidence_type,s.evidence_note,s.rejection_reason,s.decided_at,s.decided_by FROM suspensions s JOIN visits v ON v.id=s.visit_id JOIN households h ON h.id=v.household_id WHERE s.id=?`, id).Scan(&out.ID, &out.VisitID, &out.HouseholdID, &out.Label, &out.VisitDate, &out.RequesterType, &out.RequesterName, &out.ReceivedMethod, &out.ReceivedAt, &out.ReceivedBy, &out.Status, &out.Version, &out.EvidenceType, &out.EvidenceNote, &out.RejectionReason, &out.DecidedAt, &out.DecidedBy)
	if err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,recipient,method,outcome,delivery_confirmed,contacted_at,recorded_by FROM notice_records WHERE suspension_id=? ORDER BY contacted_at,id", id)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var n Notice
		if err = rows.Scan(&n.ID, &n.Recipient, &n.Method, &n.Outcome, &n.DeliveryConfirmed, &n.ContactedAt, &n.RecordedBy); err != nil {
			rows.Close()
			return out, err
		}
		out.Notices = append(out.Notices, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
