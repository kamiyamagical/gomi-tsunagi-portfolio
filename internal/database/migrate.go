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
			statement = strings.TrimSpace(statement)
			for strings.HasPrefix(statement, "--") {
				_, rest, found := strings.Cut(statement, "\n")
				if !found {
					statement = ""
					break
				}
				statement = strings.TrimSpace(rest)
			}
			if strings.TrimSpace(statement) == "" {
				continue
			}
			// Check named additive constraints/indexes before executing: MySQL DDL
			// can survive a crash before the migration receipt is written.
			parts := strings.Fields(statement)
			if len(parts) > 5 && parts[0] == "ALTER" && parts[1] == "TABLE" && parts[3] == "ADD" && (parts[4] == "CONSTRAINT" || parts[4] == "INDEX") {
				catalog, column := "TABLE_CONSTRAINTS", "CONSTRAINT_NAME"
				if parts[4] == "INDEX" {
					catalog, column = "STATISTICS", "INDEX_NAME"
				}
				var count int
				if err = c.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema."+catalog+" WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND "+column+"=?", parts[2], parts[5]).Scan(&count); err != nil {
					return err
				}
				if count > 0 {
					continue
				}
			}
			if _, err = c.ExecContext(ctx, statement); err != nil {
				// MySQL implicitly commits ALTER. A crash before recording the
				// migration can leave the additive column already present.
				var mysqlErr *mysql.MySQLError
				if strings.HasPrefix(strings.TrimSpace(statement), "ALTER TABLE ") && strings.Contains(statement, " ADD COLUMN ") && errors.As(err, &mysqlErr) && mysqlErr.Number == 1060 {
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
