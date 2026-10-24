// seed-operations simulates fictional operations through the normal business rules.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"gomi-support/internal/workflow"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	date := flag.String("date", time.Now().In(schedule.Tokyo).Format(time.DateOnly), "日本時間の基準日。再実行時は同じ日付を指定")
	flag.Parse()
	anchor, err := time.ParseInLocation(time.DateOnly, *date, schedule.Tokyo)
	if err != nil {
		return err
	}
	now := time.Now()
	if anchor.After(now) {
		return fmt.Errorf("未来の基準日は指定できません")
	}
	if err = config.Load(); err != nil {
		return err
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, unlock, err := database.Lock(ctx, db, "demo-operations")
	if err != nil {
		return err
	}
	defer unlock()
	var desk int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM accounts WHERE login_name='desk1' AND role='desk' AND active=TRUE").Scan(&desk); err != nil {
		return err
	}
	var n int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM households WHERE id BETWEEN 1001 AND 1100").Scan(&n); err != nil {
		return err
	}
	if n != 100 {
		return fmt.Errorf("先にmake seed-realisticで架空100世帯を準備してください")
	}
	plans, err := (schedule.Store{DB: db}).Plans(ctx)
	if err != nil {
		return err
	}
	// Add only this fictional cohort's visits, keeping existing assignments and results.
	for _, p := range plans {
		if p.HouseholdID < 1001 || p.HouseholdID > 1100 {
			continue
		}
		dates, e := schedule.Dates(anchor.AddDate(0, 0, -7), p.Weekdays, p.ValidFrom, p.ValidUntil)
		if e != nil {
			return e
		}
		for _, d := range dates {
			_, e = db.ExecContext(ctx, `INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at) VALUES (?,?,'burnable',?,?,?) ON DUPLICATE KEY UPDATE id=id`, p.HouseholdID, p.ID, d, p.AssignedTo, anchor.AddDate(0, 0, -7).UTC())
			if e != nil {
				return e
			}
		}
	}
	type visit struct {
		id, household, actor int64
		date, label, policy  string
	}
	rows, err := db.QueryContext(ctx, `SELECT v.id,v.household_id,v.assigned_to,DATE_FORMAT(v.visit_date,'%Y-%m-%d'),h.label,h.no_waste_action FROM visits v JOIN households h ON h.id=v.household_id WHERE v.household_id BETWEEN 1001 AND 1100 AND v.assigned_to IS NOT NULL AND v.result IS NULL AND v.schedule_status='scheduled' AND v.visit_date BETWEEN ? AND ? AND NOT EXISTS (SELECT 1 FROM suspensions s WHERE s.visit_id=v.id) ORDER BY v.visit_date,v.household_id`, anchor.AddDate(0, 0, -7).Format(time.DateOnly), *date)
	if err != nil {
		return err
	}
	var visits []visit
	for rows.Next() {
		var v visit
		if err = rows.Scan(&v.id, &v.household, &v.actor, &v.date, &v.label, &v.policy); err != nil {
			rows.Close()
			return err
		}
		visits = append(visits, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	w := workflow.Store{DB: db}
	reports, suspensions, closed := 0, 0, 0
	for _, v := range visits {
		day, _ := time.ParseInLocation(time.DateOnly, v.date, schedule.Tokyo)
		performed := day.Add(9*time.Hour + time.Duration(v.household%120)*time.Minute)
		recorded := performed.Add(10 * time.Minute)
		if recorded.After(now) {
			continue
		}
		scenario := int((v.household - 1001 + int64(day.YearDay())) % 20)
		if scenario == 19 {
			continue
		} // Keep some assigned visits unreported.
		follow := false
		in := workflow.ReportInput{Result: "collected", PerformedAt: &performed, Note: "合意した玄関外の袋を回収。置き場所に問題なし。", RequestFollowup: &follow}
		resolution := ""
		switch scenario {
		case 12, 13, 14:
			in.Result = "no_waste"
			in.Reason = "not_present"
			in.Note = "指定の置き場所に袋なし。室内へは入らず、世帯の合意方針に従って報告。"
			follow = v.policy == "contact_desk" || scenario == 14
			resolution = "本人へ電話で確認。今回は排出するごみがなかったとのこと。次回は通常予定どおりと案内済み。"
		case 15:
			in.Result = "unable_to_collect"
			in.Reason = "sorting"
			in.Note = "燃やすごみの袋に缶が混在。回収せず、分別方法の案内を窓口へ依頼。"
			follow = true
			resolution = "本人と家族へ分別方法を説明。次回の通常収集までに分別し直すことで合意。"
		case 16:
			in.Result = "unable_to_collect"
			in.Reason = "inaccessible"
			in.Note = "共用部の作業で指定場所までの通路が塞がれていた。窓口で管理者への確認が必要。"
			follow = true
			resolution = "管理者へ確認し通路の開放を確認。本人に次回の通常収集予定を伝達済み。"
		case 17:
			in.Result = "not_visited"
			in.PerformedAt = nil
			in.Reason = "route"
			in.Note = "車両の不具合により予定ルートを完了できず。窓口から本人への状況説明を依頼。"
			follow = true
			resolution = "本人へ未訪問の事情を説明し、次回の通常収集まで指定場所で保管することで合意。"
		case 18:
			if err = addSuspension(ctx, w, desk, v.id, v.household, v.label, "applied", true, day.AddDate(0, 0, -2).Add(10*time.Hour)); err != nil {
				return err
			}
			suspensions++
			if v.household%2 == 0 {
				in.Result = "not_visited"
				in.PerformedAt = nil
				in.Reason = "suspension"
				in.Note = "事前に適用された休止を確認し、訪問せず。"
			} else {
				in.Note = "休止予定だったが現場への共有が間に合わず、指定場所の袋を回収。窓口へ事実確認を依頼。"
				follow = true
			}
			resolution = "本人と現場へ確認し、休止日に回収した事実を説明。次回予定を再確認し、出発前の休止確認を担当者と共有。"
		}
		if _, err = w.Report(ctx, v.actor, v.id, in, recorded); err != nil {
			return fmt.Errorf("visit %d: %w", v.id, err)
		}
		reports++
		// Leave recent cases unresolved; close half of older cases with an explicit outcome.
		if follow && day.Before(anchor.AddDate(0, 0, -1)) && v.household%2 == 0 {
			var id int64
			if err = db.QueryRowContext(ctx, "SELECT id FROM followup_cases WHERE visit_id=?", v.id).Scan(&id); err != nil {
				return err
			}
			if _, err = w.Close(ctx, desk, id, fmt.Sprintf("seed-close-%d", id), workflow.CloseInput{Status: "closed", ExpectedVersion: 1, Resolution: resolution}, recorded.Add(3*time.Hour)); err != nil {
				return err
			}
			closed++
		}
	}
	// Use the next visit for 20 households, with pending/applied/rejected and notice states.
	rows, err = db.QueryContext(ctx, `SELECT v.id,v.household_id,h.label FROM visits v JOIN households h ON h.id=v.household_id WHERE v.household_id BETWEEN 1001 AND 1020 AND v.visit_date=(SELECT MIN(v2.visit_date) FROM visits v2 WHERE v2.household_id=v.household_id AND v2.visit_date>?) AND v.result IS NULL AND v.schedule_status='scheduled' AND NOT EXISTS(SELECT 1 FROM suspensions s WHERE s.visit_id=v.id)`, *date)
	if err != nil {
		return err
	}
	var future []visit
	for rows.Next() {
		var v visit
		if err = rows.Scan(&v.id, &v.household, &v.label); err != nil {
			rows.Close()
			return err
		}
		future = append(future, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, v := range future {
		status := "applied"
		if v.household%5 == 0 {
			status = "pending"
		}
		if v.household%5 == 1 {
			status = "rejected"
		}
		if err = addSuspension(ctx, w, desk, v.id, v.household, v.label, status, v.household%4 != 0, anchor.AddDate(0, 0, -1).Add(14*time.Hour)); err != nil {
			return err
		}
		suspensions++
	}
	log.Printf("基準日=%s: 新規報告=%d、休止申請=%d、確認案件完了=%d。既存の報告・申請は保持。", *date, reports, suspensions, closed)
	return nil
}

func addSuspension(ctx context.Context, w workflow.Store, desk, visit, household int64, label, status string, delivered bool, received time.Time) error {
	r, err := w.Suspend(ctx, desk, household, fmt.Sprintf("demo-operations-v1-suspend-%d", visit), workflow.SuspendInput{VisitID: visit, RequesterType: "resident", RequesterName: label, ReceivedMethod: "phone", ReceivedAt: received}, received)
	if err != nil {
		return err
	}
	if status == "pending" {
		return nil
	}
	decision := workflow.DecisionInput{Status: status, ExpectedVersion: 1}
	if status == "applied" {
		decision.EvidenceType = "resident_confirmed"
		decision.EvidenceNote = "本人から家族宅への外泊に伴う1回休止の希望を電話で確認。対象日と次回予定を復唱。"
	} else {
		decision.RejectionReason = "対象日の確認中に本人が通常収集を希望したため、休止は適用せず予定を維持。"
	}
	if _, err = w.Decide(ctx, desk, r.ID, decision, received.Add(15*time.Minute)); err != nil {
		return err
	}
	outcome := "undelivered"
	if delivered {
		outcome = "delivered"
	}
	_, err = w.Notice(ctx, desk, r.ID, fmt.Sprintf("demo-operations-v1-notice-%d", visit), workflow.NoticeInput{Recipient: label, Method: "phone", Outcome: outcome, DeliveryConfirmed: delivered, ContactedAt: received.Add(30 * time.Minute)}, received.Add(30*time.Minute))
	return err
}
