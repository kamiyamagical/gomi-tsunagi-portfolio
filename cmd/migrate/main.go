package main

import (
	"context"
	"log"
	"time"

	"gomi-support/internal/config"
	"gomi-support/internal/database"
)

func main() {
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal("DB設定を確認してください")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := database.Migrate(ctx, db); err != nil {
		log.Fatal(err)
	}
	log.Print("マイグレーション完了")
}
