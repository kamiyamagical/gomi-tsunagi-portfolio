package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"gomi-support/internal/access"
	"strings"
	"time"
)

type ClaimInput struct {
	ExpectedVersion int       `json:"expected_version"`
	NextAction      string    `json:"next_action"`
	DueAt           time.Time `json:"due_at"`
}
type ProgressInput struct {
	ExpectedVersion int       `json:"expected_version"`
	Note            string    `json:"note"`
	NextAction      string    `json:"next_action"`
	DueAt           time.Time `json:"due_at"`
	DueChangeReason string    `json:"due_change_reason"`
}
type HandoverInput struct {
	ExpectedVersion int    `json:"expected_version"`
	ToAccountID     int64  `json:"to_account_id"`
	Reason          string `json:"reason"`
}
type HandoverDecisionInput struct {
	ExpectedVersion int       `json:"expected_version"`
	Decision        string    `json:"decision"`
	Reason          string    `json:"reason,omitempty"`
	NextAction      string    `json:"next_action,omitempty"`
	DueAt           time.Time `json:"due_at,omitempty"`
	DueChangeReason string    `json:"due_change_reason,omitempty"`
}
type TakeoverInput struct {
	ExpectedVersion int       `json:"expected_version"`
	Reason          string    `json:"reason"`
	NextAction      string    `json:"next_action"`
	DueAt           time.Time `json:"due_at"`
	DueChangeReason string    `json:"due_change_reason"`
}

// CaseState is the explicit audit whitelist, never a household/visit snapshot.
type CaseState struct {
	Status              string     `json:"status"`
	OwnerID             *int64     `json:"owner_id"`
	OwnerName           string     `json:"owner_name"`
	OwnerSince          *time.Time `json:"owner_since"`
	NextAction          string     `json:"next_action"`
	DueAt               *time.Time `json:"due_at"`
	HandoverTo          *int64     `json:"handover_to"`
	HandoverName        string     `json:"handover_name"`
	HandoverRequestedBy *int64     `json:"handover_requested_by"`
	HandoverRequestedAt *time.Time `json:"handover_requested_at"`
	HandoverReason      string     `json:"handover_reason"`
	Resolution          string     `json:"resolution"`
	ClosedAt            *time.Time `json:"closed_at"`
	ClosedBy            *int64     `json:"closed_by"`
}

func readCaseState(ctx context.Context, tx *sql.Tx, id int64, lock bool) (CaseState, int, error) {
	var c CaseState
	var version int
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	err := tx.QueryRowContext(ctx, `SELECT c.status,c.version,c.owner_id,COALESCE(o.display_name,''),c.owner_since,c.next_action,c.due_at,c.handover_to,COALESCE(t.display_name,''),c.handover_requested_by,c.handover_requested_at,c.handover_reason,c.resolution,c.closed_at,c.closed_by FROM followup_cases c LEFT JOIN accounts o ON o.id=c.owner_id LEFT JOIN accounts t ON t.id=c.handover_to WHERE c.id=?`+suffix, id).Scan(&c.Status, &version, &c.OwnerID, &c.OwnerName, &c.OwnerSince, &c.NextAction, &c.DueAt, &c.HandoverTo, &c.HandoverName, &c.HandoverRequestedBy, &c.HandoverRequestedAt, &c.HandoverReason, &c.Resolution, &c.ClosedAt, &c.ClosedBy)
	return c, version, err
}
func deskForCase(ctx context.Context, q access.Queryer, actor, id int64, lock bool) (string, error) {
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	var name string
	err := q.QueryRowContext(ctx, `SELECT a.display_name FROM accounts a JOIN account_municipalities am ON am.account_id=a.id JOIN households h ON h.municipality_code=am.municipality_code JOIN visits v ON v.household_id=h.id JOIN followup_cases c ON c.visit_id=v.id WHERE c.id=? AND a.id=? AND a.active=TRUE AND a.role='desk' AND am.active=TRUE`+suffix, id, actor).Scan(&name)
	return name, err
}
func appendCaseEvent(ctx context.Context, tx *sql.Tx, id int64, version int, kind string, actor int64, note string, before, after any, now time.Time) error {
	var name string
	if err := tx.QueryRowContext(ctx, "SELECT display_name FROM accounts WHERE id=?", actor).Scan(&name); err != nil {
		return err
	}
	b, err := json.Marshal(before)
	if err != nil {
		return err
	}
	a, err := json.Marshal(after)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO followup_case_events(case_id,case_version,event_type,actor_id,actor_name,recorded_at,note,before_json,after_json) VALUES(?,?,?,?,?,?,?,?,?)`, id, version, kind, actor, name, now.UTC(), note, string(b), string(a))
	return err
}
func clearHandover(c *CaseState) {
	c.HandoverTo = nil
	c.HandoverName = ""
	c.HandoverRequestedBy = nil
	c.HandoverRequestedAt = nil
	c.HandoverReason = ""
}
func owned(c CaseState, actor int64) error {
	if c.OwnerID == nil || *c.OwnerID != actor {
		return &Problem{403, "現在の窓口担当だけが操作できます。"}
	}
	return nil
}
func actionDue(c *CaseState, action string, due time.Time, reason string, now time.Time) error {
	action = strings.TrimSpace(action)
	reason = strings.TrimSpace(reason)
	due = due.UTC()
	if !textOK(action, 300, true) || due.IsZero() || due.Second() != 0 || due.Nanosecond() != 0 {
		return invalid("次の行動と分単位の期限を入力してください。")
	}
	changed := c.DueAt == nil || !c.DueAt.Equal(due)
	if changed && !due.After(now) {
		return invalid("新しい期限は現在より後を指定してください。")
	}
	if !textOK(reason, 1000, changed && c.DueAt != nil) {
		return invalid("期限を変更する理由を入力してください。")
	}
	c.NextAction = action
	c.DueAt = &due
	return nil
}
func (s Store) changeCase(ctx context.Context, actor, id int64, key, kind string, version int, input any, now time.Time, change func(*sql.Tx, *CaseState, string) (string, error)) (Receipt, error) {
	if a, ok := access.Actor(ctx); ok && (a.ID != actor || a.Role != "desk") {
		return Receipt{}, &Problem{403, "窓口の権限が必要です。"}
	}
	if err := access.Resource(ctx, s.DB, "followup-cases", id); err != nil {
		return Receipt{}, err
	}
	if _, err := deskForCase(ctx, s.DB, actor, id, false); err != nil {
		return Receipt{}, err
	}
	return s.idempotent(ctx, actor, fmt.Sprintf("case:%d:%s", id, kind), key, []any{id, input}, now, func(tx *sql.Tx) (Receipt, error) {
		var visit int64
		if err := tx.QueryRowContext(ctx, "SELECT visit_id FROM followup_cases WHERE id=?", id).Scan(&visit); err != nil {
			return Receipt{}, err
		}
		if _, err := lockVisit(ctx, tx, visit); err != nil {
			return Receipt{}, err
		}
		c, v, err := readCaseState(ctx, tx, id, true)
		if err != nil {
			return Receipt{}, err
		}
		name, err := deskForCase(ctx, tx, actor, id, true)
		if err != nil {
			return Receipt{}, err
		}
		if c.Status != "open" || v != version {
			return Receipt{}, conflict("他の操作で更新されています。最新情報と入力内容を確認してください。")
		}
		before := c
		note, err := change(tx, &c, name)
		if err != nil {
			return Receipt{}, err
		}
		_, err = tx.ExecContext(ctx, `UPDATE followup_cases SET status=?,owner_id=?,owner_since=?,next_action=?,due_at=?,handover_to=?,handover_requested_by=?,handover_requested_at=?,handover_reason=?,resolution=?,closed_at=?,closed_by=?,updated_at=?,version=version+1 WHERE id=?`, c.Status, c.OwnerID, c.OwnerSince, c.NextAction, c.DueAt, c.HandoverTo, c.HandoverRequestedBy, c.HandoverRequestedAt, c.HandoverReason, c.Resolution, c.ClosedAt, c.ClosedBy, now.UTC(), id)
		if err != nil {
			return Receipt{}, err
		}
		if err = appendCaseEvent(ctx, tx, id, v+1, kind, actor, note, before, c, now); err != nil {
			return Receipt{}, err
		}
		return Receipt{id, v + 1, now.UTC()}, nil
	})
}
func (s Store) Claim(ctx context.Context, actor, id int64, key string, in ClaimInput, now time.Time) (Receipt, error) {
	in.NextAction = strings.TrimSpace(in.NextAction)
	in.DueAt = in.DueAt.UTC()
	return s.changeCase(ctx, actor, id, key, "claimed", in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if c.OwnerID != nil {
			return "", conflict("すでに担当が決まっています。")
		}
		if e := actionDue(c, in.NextAction, in.DueAt, "", now); e != nil {
			return "", e
		}
		t := now.UTC()
		c.OwnerID = &actor
		c.OwnerName = name
		c.OwnerSince = &t
		return "", nil
	})
}
func (s Store) Progress(ctx context.Context, actor, id int64, key string, in ProgressInput, now time.Time) (Receipt, error) {
	in.Note = strings.TrimSpace(in.Note)
	in.NextAction = strings.TrimSpace(in.NextAction)
	in.DueChangeReason = strings.TrimSpace(in.DueChangeReason)
	in.DueAt = in.DueAt.UTC()
	return s.changeCase(ctx, actor, id, key, "progress_recorded", in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if e := owned(*c, actor); e != nil {
			return "", e
		}
		if !textOK(in.Note, 1000, true) {
			return "", invalid("経過を1〜1000文字で入力してください。")
		}
		if e := actionDue(c, in.NextAction, in.DueAt, in.DueChangeReason, now); e != nil {
			return "", e
		}
		return eventNote(in.Note, in.DueChangeReason), nil
	})
}
func eventNote(note, reason string) string {
	if reason != "" {
		return note + "\n期限変更理由：" + reason
	}
	return note
}
func (s Store) Handover(ctx context.Context, actor, id int64, key string, in HandoverInput, now time.Time) (Receipt, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	return s.changeCase(ctx, actor, id, key, "handover_requested", in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if e := owned(*c, actor); e != nil {
			return "", e
		}
		if c.HandoverTo != nil {
			return "", conflict("引継ぎの受諾待ちです。")
		}
		if !textOK(in.Reason, 1000, true) {
			return "", invalid("引継ぎ理由を入力してください。")
		}
		target, e := deskForCase(ctx, tx, in.ToAccountID, id, true)
		if e != nil || in.ToAccountID == actor {
			if e != nil && e != sql.ErrNoRows {
				return "", e
			}
			return "", invalid("指定先を選び直してください。")
		}
		t := now.UTC()
		c.HandoverTo = &in.ToAccountID
		c.HandoverName = target
		c.HandoverRequestedBy = &actor
		c.HandoverRequestedAt = &t
		c.HandoverReason = in.Reason
		return in.Reason, nil
	})
}
func (s Store) HandoverDecision(ctx context.Context, actor, id int64, key string, in HandoverDecisionInput, now time.Time) (Receipt, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.NextAction = strings.TrimSpace(in.NextAction)
	in.DueChangeReason = strings.TrimSpace(in.DueChangeReason)
	in.DueAt = in.DueAt.UTC()
	kinds := map[string]string{"accept": "handover_accepted", "decline": "handover_declined", "cancel": "handover_cancelled"}
	kind, ok := kinds[in.Decision]
	if !ok {
		return Receipt{}, invalid("引継ぎの操作を選んでください。")
	}
	return s.changeCase(ctx, actor, id, key, kind, in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if c.HandoverTo == nil {
			return "", conflict("待機中の引継ぎはありません。")
		}
		if in.Decision == "cancel" {
			if e := owned(*c, actor); e != nil {
				return "", e
			}
		} else if *c.HandoverTo != actor {
			return "", &Problem{403, "指定された引継ぎ先だけが操作できます。"}
		}
		if in.Decision == "accept" {
			if e := actionDue(c, in.NextAction, in.DueAt, in.DueChangeReason, now); e != nil {
				return "", e
			}
			t := now.UTC()
			c.OwnerID = &actor
			c.OwnerName = name
			c.OwnerSince = &t
		} else if !textOK(in.Reason, 1000, true) {
			return "", invalid("理由を入力してください。")
		}
		clearHandover(c)
		return eventNote(in.Reason, in.DueChangeReason), nil
	})
}
func (s Store) Takeover(ctx context.Context, actor, id int64, key string, in TakeoverInput, now time.Time) (Receipt, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.NextAction = strings.TrimSpace(in.NextAction)
	in.DueChangeReason = strings.TrimSpace(in.DueChangeReason)
	in.DueAt = in.DueAt.UTC()
	return s.changeCase(ctx, actor, id, key, "taken_over", in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if c.OwnerID == nil || *c.OwnerID == actor {
			return "", conflict("代理引受の対象ではありません。")
		}
		if !textOK(in.Reason, 1000, true) {
			return "", invalid("代理引受の理由を入力してください。")
		}
		if e := actionDue(c, in.NextAction, in.DueAt, in.DueChangeReason, now); e != nil {
			return "", e
		}
		t := now.UTC()
		c.OwnerID = &actor
		c.OwnerName = name
		c.OwnerSince = &t
		clearHandover(c)
		return eventNote(in.Reason, in.DueChangeReason), nil
	})
}
func (s Store) Close(ctx context.Context, actor, id int64, key string, in CloseInput, now time.Time) (Receipt, error) {
	in.Resolution = strings.TrimSpace(in.Resolution)
	return s.changeCase(ctx, actor, id, key, "closed", in.ExpectedVersion, in, now, func(tx *sql.Tx, c *CaseState, name string) (string, error) {
		if c.OwnerID != nil {
			if e := owned(*c, actor); e != nil {
				return "", e
			}
		}
		if c.HandoverTo != nil {
			return "", conflict("引継ぎ依頼を取り消してから完了してください。")
		}
		if in.Status != "closed" || !textOK(in.Resolution, 1000, true) {
			return "", invalid("確認結果を入力してください。")
		}
		t := now.UTC()
		note := ""
		if c.OwnerID == nil {
			c.OwnerID = &actor
			c.OwnerName = name
			c.OwnerSince = &t
			note = "未担当から引き受けて完了"
		}
		c.Status = "closed"
		c.Resolution = in.Resolution
		c.ClosedBy = &actor
		c.ClosedAt = &t
		return note, nil
	})
}
