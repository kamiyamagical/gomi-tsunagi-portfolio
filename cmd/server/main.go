package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"gomi-support/internal/calendar"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/httpapi"
	"gomi-support/internal/schedule"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	addr := config.Value("APP_ADDR", "127.0.0.1:8080")
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal("DB設定を確認してください")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	n, genErr := (schedule.Store{DB: db}).Run(ctx, time.Now(), "startup", nil)
	cancel()
	if genErr != nil {
		log.Printf("起動時の予定補完に失敗しました。DB・マイグレーション・有効版を確認: %v", genErr)
	} else {
		log.Printf("起動時の予定補完: %d件", n)
	}
	server := &http.Server{Addr: addr, Handler: httpapi.New(calendar.Store{DB: db}, httpapi.Options{DB: db, Origins: strings.Split(config.Value("ALLOWED_ORIGINS", "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:8080,http://localhost:8080"), ","), SecureCookie: config.Value("COOKIE_SECURE", "false") == "true", StaticDir: config.Value("STATIC_DIR", "frontend/dist")}), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("server listening on http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
