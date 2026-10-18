package main

import (
	"context"
	"encoding/json"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/schedule"
	"log"
	"os"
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	plans, err := (schedule.Store{DB: db}).Plans(ctx)
	if err != nil {
		log.Fatal(err)
	}
	var visits, unassigned int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(assigned_to IS NULL),0) FROM visits").Scan(&visits, &unassigned); err != nil {
		log.Fatal(err)
	}
	type Job struct {
		Trigger    string    `json:"trigger"`
		Import     string    `json:"import"`
		Generation string    `json:"generation"`
		Generated  int       `json:"generated"`
		Started    time.Time `json:"started_at"`
	}
	jobs := []Job{}
	rows, err := db.QueryContext(ctx, "SELECT trigger_name,import_status,generation_status,generated_count,started_at FROM job_runs ORDER BY id DESC LIMIT 10")
	if err != nil {
		log.Fatal(err)
	}
	for rows.Next() {
		var j Job
		if err = rows.Scan(&j.Trigger, &j.Import, &j.Generation, &j.Generated, &j.Started); err != nil {
			log.Fatal(err)
		}
		jobs = append(jobs, j)
	}
	if err = rows.Err(); err != nil {
		log.Fatal(err)
	}
	rows.Close()
	report := struct {
		Plans      []schedule.Plan `json:"plans"`
		Visits     int             `json:"visits"`
		Unassigned int             `json:"unassigned"`
		Jobs       []Job           `json:"recent_jobs"`
	}{plans, visits, unassigned, jobs}
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	if err = e.Encode(report); err != nil {
		log.Fatal(err)
	}
}
