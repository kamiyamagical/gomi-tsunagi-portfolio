// Revoke overly broad grants on named demo family accounts; do not delete history.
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
	n, err := (schedule.Store{DB: db}).RestrictDemoFamilyAccess(ctx, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("家族用デモアカウントの過剰な閲覧許可を%d件失効しました", n)
}
