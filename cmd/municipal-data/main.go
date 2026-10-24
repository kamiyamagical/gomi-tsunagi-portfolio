package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	action := flag.String("action", "status", "init, prepare, convert-csv, stage, approve, refresh, status")
	docPath := flag.String("document", "", "reviewed JSON path")
	original := flag.String("original", "", "original source file path")
	id := flag.Int64("id", 0, "dataset ID")
	reviewer := flag.String("reviewer", "", "content/license reviewer")
	sourceID := flag.String("source", "", "source ID for prepare")
	code := flag.String("municipality", "", "municipality code for CSV conversion")
	flag.Parse()
	if *action == "prepare" {
		source, ok := municipal.LookupSource(*sourceID)
		if !ok {
			log.Fatal("unknown source")
		}
		raw, e := os.ReadFile(*original)
		if e != nil {
			log.Fatal(e)
		}
		d, e := municipal.Prepare(source, raw)
		if e != nil {
			log.Fatal(e)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if e = enc.Encode(d); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *action == "convert-csv" {
		raw, e := os.ReadFile(*original)
		if e != nil {
			log.Fatal(e)
		}
		out, e := municipal.ConvertCSV(*code, raw, nil)
		if e != nil {
			log.Fatal(e)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if e = enc.Encode(out); e != nil {
			log.Fatal(e)
		}
		return
	}
	if e := config.Load(); e != nil {
		log.Fatal(e)
	}
	db, e := database.Open(config.DSN())
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	s := municipal.Store{DB: db}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	switch *action {
	case "init":
		e = s.Init(ctx)
	case "stage":
		var raw, doc []byte
		doc, e = os.ReadFile(*docPath)
		if e == nil {
			raw, e = os.ReadFile(*original)
		}
		var d municipal.Document
		if e == nil {
			e = json.Unmarshal(doc, &d)
		}
		if e == nil {
			var n int64
			n, e = s.Stage(ctx, raw, d, time.Now())
			fmt.Println(n)
		}
	case "approve":
		e = s.Approve(ctx, *id, *reviewer, time.Now())
	case "refresh":
		if *sourceID != "" {
			source, ok := municipal.LookupSource(*sourceID)
			if !ok {
				log.Fatal("unknown source")
			}
			e = s.RefreshSources(ctx, time.Now(), &http.Client{Timeout: 30 * time.Second}, []municipal.Municipality{source})
		} else {
			e = s.Refresh(ctx, time.Now())
		}
	case "status":
		var out []municipal.Snapshot
		out, e = s.Snapshots(ctx, time.Now())
		if e == nil {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			e = enc.Encode(out)
		}
	default:
		e = fmt.Errorf("unknown action")
	}
	if e != nil {
		log.Fatal(e)
	}
}
