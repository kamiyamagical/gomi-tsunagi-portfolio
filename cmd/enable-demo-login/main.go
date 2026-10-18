package main

import (
	"context"
	"fmt"
	"gomi-support/internal/auth"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"log"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
	log.Print("6名のログインを有効化しました。資格情報: output/demo-credentials.txt（Git対象外・所有者のみ閲覧）")
}
func run() error {
	if err := config.Load(); err != nil {
		return err
	}
	db, err := database.Open(config.DSN())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err = os.MkdirAll("output", 0700); err != nil {
		return err
	}
	f, err := os.OpenFile("output/demo-credentials.txt", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("資格情報ファイルは既存です。既存ファイルを使用してください。新規の場合はoutputの権限も確認: %w", err)
	}
	committed := false
	defer func() {
		f.Close()
		if !committed {
			_ = os.Remove("output/demo-credentials.txt")
		}
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, name := range []string{"desk1", "desk2", "field1", "field2", "supporter1", "supporter2"} {
		password := auth.Token()[:24]
		hash, err := auth.Hash(password)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE accounts SET password_hash=?,active=TRUE WHERE id=? AND login_name=? AND password_hash IS NULL", hash, i+1, name)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("初期アカウントがないか資格情報は設定済みです。DBの更新はロールバックされます")
		}
		if _, err = fmt.Fprintf(f, "%s %s\n", name, password); err != nil {
			return err
		}
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		// Keep the file on an ambiguous commit result so credentials are recoverable.
		committed = true
		return fmt.Errorf("DB確定結果を確認できません。資格情報ファイルを保持しました: %w", err)
	}
	committed = true
	return nil
}
