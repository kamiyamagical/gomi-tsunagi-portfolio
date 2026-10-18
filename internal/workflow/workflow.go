package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gomi-support/internal/auth"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
)

type Problem struct {
	Status  int
	Message string
}

func (p *Problem) Error() string    { return p.Message }
func invalid(message string) error  { return &Problem{422, message} }
func conflict(message string) error { return &Problem{409, message} }

type Store struct{ DB *sql.DB }
type Receipt struct {
	ID        int64     `json:"id"`
	Version   int       `json:"version"`
	FetchedAt time.Time `json:"fetched_at"`
}
type SuspendInput struct {
	VisitID        int64     `json:"visit_id"`
	RequesterType  string    `json:"requester_type"`
	RequesterName  string    `json:"requester_name"`
	ReceivedMethod string    `json:"received_method"`
	ReceivedAt     time.Time `json:"received_at"`
}
type DecisionInput struct {
	Status          string `json:"status"`
	ExpectedVersion int    `json:"expected_version"`
	EvidenceType    string `json:"evidence_type"`
	EvidenceNote    string `json:"evidence_note"`
	RejectionReason string `json:"rejection_reason"`
}
type NoticeInput struct {
	Recipient         string    `json:"recipient"`
	Method            string    `json:"method"`
	Outcome           string    `json:"outcome"`
	DeliveryConfirmed bool      `json:"delivery_confirmed"`
	ContactedAt       time.Time `json:"contacted_at"`
}
type ReportInput struct {
	Result          string     `json:"result"`
	PerformedAt     *time.Time `json:"performed_at"`
	Reason          string     `json:"reason"`
	Note            string     `json:"note"`
	RequestFollowup *bool      `json:"request_followup"`
}
type CloseInput struct {
	Status          string `json:"status"`
	ExpectedVersion int    `json:"expected_version"`
	Resolution      string `json:"resolution"`
}
type lockedVisit struct {
	ID, HouseholdID      int64
	Date, Status, Policy string
	Assigned             *int64
	Result               *string
}

func lockVisit(ctx context.Context, tx *sql.Tx, id int64) (lockedVisit, error) {
	var v lockedVisit
	err := tx.QueryRowContext(ctx, `SELECT v.id,v.household_id,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),v.schedule_status,v.assigned_to,v.result,h.no_waste_action FROM visits v JOIN households h ON h.id=v.household_id WHERE v.id=? FOR UPDATE`, id).Scan(&v.ID, &v.HouseholdID, &v.Date, &v.Status, &v.Assigned, &v.Result, &v.Policy)
	return v, err
}
func member(v string, options ...string) bool {
	for _, o := range options {
		if v == o {
			return true
		}
	}
	return false
}
func textOK(v string, max int, required bool) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) <= max && (!required || strings.TrimSpace(v) != "")
}
func nonFuture(t, now time.Time) bool { return !t.IsZero() && !t.After(now) }
func today(now time.Time) string      { return now.In(schedule.Tokyo).Format(time.DateOnly) }
func hash(v any) string               { b, _ := json.Marshal(v); return auth.Digest(string(b)) }

// A connection-scoped key lock serializes retries even across different targets.
// Business transactions always lock the visit before its associated records.
func (s Store) idempotent(ctx context.Context, actor int64, op, key string, input any, now time.Time, fn func(*sql.Tx) (Receipt, error)) (Receipt, error) {
	if !textOK(key, 100, true) {
		return Receipt{}, invalid("Idempotency-Keyを1〜100文字で指定してください。")
	}
	c, unlock, err := database.Lock(ctx, s.DB, "idem:"+hash([]any{actor, op, key})[:32])
	if err != nil {
		return Receipt{}, err
	}
	defer unlock()
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	var oldHash string
	var raw []byte
	err = tx.QueryRowContext(ctx, "SELECT input_hash,response_json FROM idempotency_records WHERE account_id=? AND operation_name=? AND request_key=?", actor, op, key).Scan(&oldHash, &raw)
	digest := hash(input)
	if err == nil {
		if digest != oldHash {
			return Receipt{}, conflict("同じ再送キーで異なる内容は登録できません。")
		}
		var response Receipt
		if err = json.Unmarshal(raw, &response); err != nil {
			return Receipt{}, err
		}
		return response, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, err
	}
	response, err := fn(tx)
	if err != nil {
		return response, err
	}
	raw, err = json.Marshal(response)
	if err != nil {
		return response, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO idempotency_records (account_id,operation_name,request_key,input_hash,response_json,created_at) VALUES (?,?,?,?,?,?)", actor, op, key, digest, string(raw), now.UTC())
	if err != nil {
		return response, err
	}
	return response, tx.Commit()
}
func (s Store) Suspend(ctx context.Context, actor, household int64, key string, in SuspendInput, now time.Time) (Receipt, error) {
	in.RequesterName = strings.TrimSpace(in.RequesterName)
	in.ReceivedAt = in.ReceivedAt.UTC()
	return s.idempotent(ctx, actor, "suspension", key, struct {
		Household int64
		Input     SuspendInput
	}{household, in}, now, func(tx *sql.Tx) (Receipt, error) {
		v, err := lockVisit(ctx, tx, in.VisitID)
		if err != nil {
			return Receipt{}, err
		}
		if v.HouseholdID != household {
			return Receipt{}, sql.ErrNoRows
		}
		if v.Date <= today(now) {
			return Receipt{}, invalid("休止は日本時間の明日以降の訪問だけ受け付けます。")
		}
		if v.Result != nil {
			return Receipt{}, conflict("報告済みの訪問は休止できません。")
		}
		if !member(in.RequesterType, "resident", "proxy") || !textOK(in.RequesterName, 100, in.RequesterType == "proxy") || !member(in.ReceivedMethod, "phone", "in_person", "paper") || !nonFuture(in.ReceivedAt, now) {
			return Receipt{}, invalid("申出者・受付方法・受付日時を確認してください。")
		}
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM suspensions WHERE visit_id=? AND status IN ('pending','applied')", in.VisitID).Scan(&count); err != nil {
			return Receipt{}, err
		}
		if count > 0 {
			return Receipt{}, conflict("受付中または適用済みの申請があります。")
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO suspensions (visit_id,requester_type,requester_name,received_method,received_at,received_by,created_at) VALUES (?,?,?,?,?,?,?)`, in.VisitID, in.RequesterType, in.RequesterName, in.ReceivedMethod, in.ReceivedAt, actor, now.UTC())
		if err != nil {
			return Receipt{}, err
		}
		id, err := r.LastInsertId()
		return Receipt{id, 1, now.UTC()}, err
	})
}
func (s Store) Decide(ctx context.Context, actor, id int64, in DecisionInput, now time.Time) (Receipt, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	var visit int64
	if err = tx.QueryRowContext(ctx, "SELECT visit_id FROM suspensions WHERE id=?", id).Scan(&visit); err != nil {
		return Receipt{}, err
	}
	v, err := lockVisit(ctx, tx, visit)
	if err != nil {
		return Receipt{}, err
	}
	var status string
	var version int
	var received time.Time
	if err = tx.QueryRowContext(ctx, "SELECT status,version,received_at FROM suspensions WHERE id=? FOR UPDATE", id).Scan(&status, &version, &received); err != nil {
		return Receipt{}, err
	}
	if status != "pending" || version != in.ExpectedVersion {
		return Receipt{}, conflict("他の操作で更新されています。最新情報を取得してください。")
	}
	if now.Before(received) || !textOK(in.EvidenceNote, 1000, false) || !textOK(in.RejectionReason, 1000, false) {
		return Receipt{}, invalid("判断内容を確認してください。")
	}
	if in.Status == "applied" {
		if v.Date <= today(now) {
			return Receipt{}, invalid("当日・過去日の休止は適用できません。理由を記録して却下してください。")
		}
		if v.Result != nil {
			return Receipt{}, conflict("報告済みの訪問には適用できません。")
		}
		if !member(in.EvidenceType, "resident_confirmed", "authorized_helper") || (in.EvidenceType == "authorized_helper" && !textOK(in.EvidenceNote, 1000, true)) {
			return Receipt{}, invalid("本人意思の根拠を確認してください。代理連絡には根拠の記録が必要です。")
		}
		if _, err = tx.ExecContext(ctx, "UPDATE visits SET schedule_status='suspended' WHERE id=?", visit); err != nil {
			return Receipt{}, err
		}
	} else if in.Status != "rejected" || !textOK(in.RejectionReason, 1000, true) {
		return Receipt{}, invalid("却下には理由を入力してください。")
	}
	_, err = tx.ExecContext(ctx, `UPDATE suspensions SET status=?,evidence_type=?,evidence_note=?,rejection_reason=?,decided_at=?,decided_by=?,version=version+1 WHERE id=?`, in.Status, in.EvidenceType, strings.TrimSpace(in.EvidenceNote), strings.TrimSpace(in.RejectionReason), now.UTC(), actor, id)
	if err != nil {
		return Receipt{}, err
	}
	return Receipt{id, version + 1, now.UTC()}, tx.Commit()
}
func (s Store) Notice(ctx context.Context, actor, id int64, key string, in NoticeInput, now time.Time) (Receipt, error) {
	in.Recipient = strings.TrimSpace(in.Recipient)
	in.ContactedAt = in.ContactedAt.UTC()
	return s.idempotent(ctx, actor, "notice", key, struct {
		Suspension int64
		Input      NoticeInput
	}{id, in}, now, func(tx *sql.Tx) (Receipt, error) {
		var visit int64
		if err := tx.QueryRowContext(ctx, "SELECT visit_id FROM suspensions WHERE id=?", id).Scan(&visit); err != nil {
			return Receipt{}, err
		}
		if _, err := lockVisit(ctx, tx, visit); err != nil {
			return Receipt{}, err
		}
		var decided *time.Time
		var status string
		if err := tx.QueryRowContext(ctx, "SELECT decided_at,status FROM suspensions WHERE id=? FOR UPDATE", id).Scan(&decided, &status); err != nil {
			return Receipt{}, err
		}
		if status == "pending" || decided == nil {
			return Receipt{}, invalid("休止の判断後に結果連絡を記録してください。")
		}
		if !textOK(in.Recipient, 100, true) || !member(in.Method, "phone", "in_person", "paper") || !member(in.Outcome, "delivered", "undelivered") || !nonFuture(in.ContactedAt, now) || in.ContactedAt.Before(*decided) {
			return Receipt{}, invalid("相手・方法・結果・連絡日時を確認してください。判断前や未来の連絡は登録できません。")
		}
		if in.Outcome == "delivered" && !in.DeliveryConfirmed {
			return Receipt{}, invalid("実際に結果が伝わったことを確認してください。紙の発送だけでは伝達済みにできません。")
		}
		if in.Outcome == "undelivered" && in.DeliveryConfirmed {
			return Receipt{}, invalid("連絡結果と伝達確認が一致していません。")
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO notice_records (suspension_id,recipient,method,outcome,delivery_confirmed,contacted_at,recorded_at,recorded_by) VALUES (?,?,?,?,?,?,?,?)`, id, in.Recipient, in.Method, in.Outcome, in.DeliveryConfirmed, in.ContactedAt, now.UTC(), actor)
		if err != nil {
			return Receipt{}, err
		}
		newID, err := r.LastInsertId()
		return Receipt{newID, 1, now.UTC()}, err
	})
}
func ValidateReport(in ReportInput, vDate, status, policy string, now time.Time) error {
	if in.RequestFollowup == nil || !textOK(in.Note, 1000, false) || !textOK(in.Reason, 32, false) || vDate > today(now) {
		return invalid("報告日・確認依頼の要否・入力文字数を確認してください。")
	}
	if !member(in.Result, "collected", "no_waste", "unable_to_collect", "not_visited") {
		return invalid("収集結果を選択してください。")
	}
	if in.Result != "not_visited" && (in.PerformedAt == nil || !nonFuture(*in.PerformedAt, now) || in.PerformedAt.In(schedule.Tokyo).Format(time.DateOnly) != vDate) {
		return invalid("実施時刻は訪問日と同じ日本日付で、現在以前を指定してください。")
	}
	need := false
	switch in.Result {
	case "collected":
		if in.Reason != "" {
			return invalid("収集済みには理由を指定しません。")
		}
	case "no_waste":
		if in.Reason != "not_present" {
			return invalid("ごみなしの理由はnot_presentです。")
		}
		need = policy == "contact_desk"
	case "unable_to_collect":
		if !member(in.Reason, "sorting", "hazard", "inaccessible", "other") || !textOK(in.Note, 1000, true) {
			return invalid("収集できない理由と状況メモを入力してください。")
		}
		need = true
	case "not_visited":
		if in.PerformedAt != nil || !member(in.Reason, "weather", "route", "suspension", "other") {
			return invalid("未訪問は実施時刻を空にし、未訪問の理由を選択してください。")
		}
		if in.Reason == "suspension" {
			if status != "suspended" {
				return invalid("休止が確定していません。")
			}
		} else {
			if !textOK(in.Note, 1000, true) {
				return invalid("未訪問の状況メモを入力してください。")
			}
			need = true
		}
	}
	if need && !*in.RequestFollowup {
		return invalid("この結果・世帯方針では窓口への確認依頼が必要です。")
	}
	return nil
}
func (s Store) Report(ctx context.Context, actor, id int64, in ReportInput, now time.Time) (Receipt, error) {
	in.Note = strings.TrimSpace(in.Note)
	if in.PerformedAt != nil {
		t := in.PerformedAt.UTC()
		in.PerformedAt = &t
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	v, err := lockVisit(ctx, tx, id)
	if err != nil {
		return Receipt{}, err
	}
	if v.Assigned == nil || *v.Assigned != actor {
		return Receipt{}, sql.ErrNoRows
	}
	var oldHash string
	err = tx.QueryRowContext(ctx, "SELECT input_hash FROM visit_reports WHERE visit_id=?", id).Scan(&oldHash)
	if err == nil {
		if oldHash != hash(in) {
			return Receipt{}, conflict("この訪問には別の報告が登録済みです。訂正・同日の再訪問はこの版では扱いません。")
		}
		return Receipt{id, 1, now.UTC()}, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, err
	}
	if v.Result != nil {
		return Receipt{}, conflict("報告済みの訪問です。")
	}
	if err = ValidateReport(in, v.Date, v.Status, v.Policy, now); err != nil {
		return Receipt{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO visit_reports (visit_id,input_hash,result,performed_at,reason,note,request_followup,reported_by,reported_at) VALUES (?,?,?,?,?,?,?,?,?)`, id, hash(in), in.Result, in.PerformedAt, in.Reason, in.Note, *in.RequestFollowup, actor, now.UTC())
	if err != nil {
		return Receipt{}, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE visits SET result=?,performed_at=? WHERE id=?", in.Result, in.PerformedAt, id)
	if err != nil {
		return Receipt{}, err
	}
	mismatch := v.Status == "suspended" && in.Result != "not_visited"
	if mismatch || *in.RequestFollowup {
		_, err = tx.ExecContext(ctx, "INSERT INTO followup_cases (visit_id,requested,schedule_report_mismatch,created_at) VALUES (?,?,?,?)", id, *in.RequestFollowup, mismatch, now.UTC())
		if err != nil {
			return Receipt{}, err
		}
	}
	return Receipt{id, 1, now.UTC()}, tx.Commit()
}
func (s Store) Close(ctx context.Context, actor, id int64, in CloseInput, now time.Time) (Receipt, error) {
	if in.Status != "closed" || !textOK(in.Resolution, 1000, true) {
		return Receipt{}, invalid("確認結果を入力して完了してください。")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()
	var visit int64
	if err = tx.QueryRowContext(ctx, "SELECT visit_id FROM followup_cases WHERE id=?", id).Scan(&visit); err != nil {
		return Receipt{}, err
	}
	if _, err = lockVisit(ctx, tx, visit); err != nil {
		return Receipt{}, err
	}
	var status string
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT status,version FROM followup_cases WHERE id=? FOR UPDATE", id).Scan(&status, &version); err != nil {
		return Receipt{}, err
	}
	if status != "open" || version != in.ExpectedVersion {
		return Receipt{}, conflict("他の操作で更新されています。最新情報を取得してください。")
	}
	_, err = tx.ExecContext(ctx, "UPDATE followup_cases SET status='closed',resolution=?,closed_at=?,closed_by=?,version=version+1 WHERE id=?", strings.TrimSpace(in.Resolution), now.UTC(), actor, id)
	if err != nil {
		return Receipt{}, err
	}
	return Receipt{id, version + 1, now.UTC()}, tx.Commit()
}
