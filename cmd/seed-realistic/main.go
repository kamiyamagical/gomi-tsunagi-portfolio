// seed-realistic adds realistic fictional profiles without changing existing demo records.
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
	now := time.Now()
	s := schedule.Store{DB: db}
	n, err := s.SeedRealistic(ctx, now)
	if err != nil {
		log.Fatal(err)
	}
	visits, err := s.Run(ctx, now, "manual", nil)
	if err != nil {
		log.Fatal(err)
	}
	var households, plans, grants, total int
	err = db.QueryRowContext(ctx, `SELECT
 (SELECT COUNT(*) FROM households WHERE id BETWEEN 1001 AND 1100),
 (SELECT COUNT(*) FROM support_plans WHERE household_id BETWEEN 1001 AND 1100),
 (SELECT COUNT(*) FROM household_access_grants WHERE household_id BETWEEN 1001 AND 1100),
 (SELECT COUNT(*) FROM visits WHERE household_id BETWEEN 1001 AND 1100)`).Scan(&households, &plans, &grants, &total)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("追加=%d世帯 / 訪問生成=%d件。DB確認: 対象世帯=%d、計画=%d、閲覧許可=%d、訪問=%d", n, visits, households, plans, grants, total)
}
