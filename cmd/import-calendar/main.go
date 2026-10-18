package main

import (
	"context"
	"flag"
	"io"
	"log"
	"os"
	"time"

	"gomi-support/internal/calendar"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
)

func main() {
	path := flag.String("file", "data/reference/chuo_gomitoshigen_20261011.csv", "保存済み中央区CSV（CP932）")
	flag.Parse()
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	f, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, calendar.MaxBytes+1))
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal("DB設定を確認してください")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	id, err := (calendar.Store{DB: db}).Import(ctx, raw)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("CSV取込完了: dataset_id=%d", id)
}
