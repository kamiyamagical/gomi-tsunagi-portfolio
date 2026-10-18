// prepare-demo adds historical fictional visits for delayed-report demonstrations.
package main

import (
	"context"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"log"
	"time"
)

func main() {
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	s := schedule.Store{DB: db}
	plans, err := s.Plans(ctx)
	if err != nil {
		log.Fatal(err)
	}
	now := time.Now()
	today := now.In(schedule.Tokyo).Format(time.DateOnly)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()
	var count int64
	for _, p := range plans {
		dates, err := schedule.Dates(now.AddDate(0, 0, -7), p.Weekdays, p.ValidFrom, p.ValidUntil)
		if err != nil {
			log.Fatal(err)
		}
		for _, date := range dates {
			if date >= today {
				continue
			}
			r, err := tx.ExecContext(ctx, `INSERT INTO visits (household_id,plan_id,waste_type,visit_date,assigned_to,created_at) VALUES (?,?,'burnable',?,?,?) ON DUPLICATE KEY UPDATE id=id`, p.HouseholdID, p.ID, date, p.AssignedTo, now.UTC())
			if err != nil {
				log.Fatal(err)
			}
			n, err := r.RowsAffected()
			if err != nil {
				log.Fatal(err)
			}
			count += n
		}
	}
	if err = tx.Commit(); err != nil {
		log.Fatal(err)
	}
	log.Printf("遅延報告デモ用に過去7日間の架空訪問を%d件追加。既存記録は維持しました。", count)
}
