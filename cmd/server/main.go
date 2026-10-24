package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"gomi-support/internal/calendar"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/httpapi"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	addr := config.Value("APP_ADDR", "127.0.0.1:8080")
	var devAccounts []httpapi.DevAccount
	if config.Value("DEV_ROLE_SWITCH", "false") == "true" {
		host, _, err := net.SplitHostPort(addr)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			log.Fatal("DEV_ROLE_SWITCH requires an explicit loopback APP_ADDR")
		}
		raw, err := os.ReadFile(config.Value("DEV_CREDENTIALS_FILE", "output/demo-credentials.txt"))
		if err != nil {
			log.Fatal("開発用の資格情報ファイルを読み取れません")
		}
		labels := map[string]string{"desk1": "窓口 1", "desk2": "窓口 2", "field1": "収集担当者 1", "field2": "収集担当者 2", "supporter1": "家族・関係者 1", "supporter2": "家族・関係者 2"}
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 && labels[fields[0]] != "" {
				devAccounts = append(devAccounts, httpapi.DevAccount{LoginName: fields[0], Label: labels[fields[0]], Password: fields[1]})
			}
		}
		if len(devAccounts) == 0 {
			log.Fatal("開発用アカウントがありません")
		}
		fmt.Println("開発用の役割切り替えが有効です（ローカル限定・操作は開発DBに保存されます）")
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		log.Fatal("DB設定を確認してください")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	if e := (municipal.Store{DB: db}).Init(ctx); e != nil {
		log.Printf("公開資料台帳の初期化に失敗: %v", e)
	}
	n, genErr := (schedule.Store{DB: db}).Run(ctx, time.Now(), "startup", nil)
	cancel()
	if genErr != nil {
		log.Printf("起動時の予定補完に失敗しました。DB・マイグレーション・有効版を確認: %v", genErr)
	} else {
		log.Printf("起動時の予定補完: %d件", n)
	}
	server := &http.Server{Addr: addr, Handler: httpapi.New(calendar.Store{DB: db}, httpapi.Options{DevAccounts: devAccounts, DB: db, Origins: strings.Split(config.Value("ALLOWED_ORIGINS", "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:8080,http://localhost:8080"), ","), SecureCookie: config.Value("COOKIE_SECURE", "false") == "true", StaticDir: config.Value("STATIC_DIR", "frontend/dist")}), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("server listening on http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
