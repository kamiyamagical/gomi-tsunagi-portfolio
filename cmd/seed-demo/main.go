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
	if err = s.Seed(ctx, time.Now()); err != nil {
		log.Fatal(err)
	}
	n, err := s.Run(ctx, time.Now(), "manual", nil)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("架空10世帯・6名・計画・閲覧許可を準備。生成件数=%d。ログインは工程3で追加します", n)
}
