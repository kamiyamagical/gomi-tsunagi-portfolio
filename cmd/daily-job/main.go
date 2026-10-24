package main

import (
	"context"
	"errors"
	"flag"
	"gomi-support/internal/calendar"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
	"log"
	"time"
)

func main() {
	trigger := flag.String("trigger", "manual", "manual or scheduler")
	flag.Parse()
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	n, err := (schedule.Store{DB: db}).Run(ctx, time.Now(), *trigger, func(c context.Context) (int64, error) {
		id, oldErr := (calendar.Store{DB: db}).FetchImport(c)
		publicErr := (municipal.Store{DB: db}).Refresh(c, time.Now())
		return id, errors.Join(oldErr, publicErr)
	})
	log.Printf("生成件数=%d trigger=%s", n, *trigger)
	if err != nil {
		log.Fatal(err)
	}
}
