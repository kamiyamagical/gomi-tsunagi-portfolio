package database

import (
	"context"
	"database/sql"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Open is lazy so the HTTP process can return 503 while MySQL is unavailable.
func Open(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	return db, nil
}

// Lock serializes a CLI operation across processes, on one physical connection.
func Lock(ctx context.Context, db *sql.DB, name string) (*sql.Conn, func(), error) {
	c, err := db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	var ok sql.NullInt64
	err = c.QueryRowContext(ctx, "SELECT GET_LOCK(SHA2(CONCAT(DATABASE(), ?), 256), 10)", ":"+name).Scan(&ok)
	if err != nil || !ok.Valid || ok.Int64 != 1 {
		c.Close()
		if err == nil {
			err = context.DeadlineExceeded
		}
		return nil, nil, err
	}
	return c, func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = c.ExecContext(cleanup, "SELECT RELEASE_LOCK(SHA2(CONCAT(DATABASE(), ?), 256))", ":"+name)
		c.Close()
	}, nil
}
