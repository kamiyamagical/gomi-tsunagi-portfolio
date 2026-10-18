package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"strings"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate uses rerunnable CREATE statements because MySQL DDL implicitly commits.
// New migrations must also be recoverable after interruption.
func Migrate(ctx context.Context, db *sql.DB) error {
	c, unlock, err := Lock(ctx, db, "migrations")
	if err != nil {
		return err
	}
	defer unlock()
	_, err = c.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version VARCHAR(128) PRIMARY KEY, checksum CHAR(64) NOT NULL,
		applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
	) ENGINE=InnoDB`)
	if err != nil {
		return err
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		body, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(body))
		var existing string
		err = c.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version = ?", entry.Name()).Scan(&existing)
		if err == nil {
			if hash != existing {
				return fmt.Errorf("applied migration changed: %s", entry.Name())
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// These migration files contain plain DDL, no stored routines or quoted semicolons.
		for _, statement := range strings.Split(string(body), ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err = c.ExecContext(ctx, statement); err != nil {
				// MySQL implicitly commits ALTER. A crash before recording the
				// migration can leave the additive column already present.
				var mysqlErr *mysql.MySQLError
				if strings.HasPrefix(strings.TrimSpace(statement), "ALTER TABLE visits ADD COLUMN performed_at ") && errors.As(err, &mysqlErr) && mysqlErr.Number == 1060 {
					continue
				}
				return fmt.Errorf("%s: %w", entry.Name(), err)
			}
		}
		if _, err = c.ExecContext(ctx, "INSERT INTO schema_migrations (version, checksum) VALUES (?, ?)", entry.Name(), hash); err != nil {
			return err
		}
	}
	return nil
}
