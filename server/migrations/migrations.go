// Package migrations applies the server's embedded, forward-only PostgreSQL
// schema migrations in filename order.
package migrations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed *.sql
var migrationFiles embed.FS

const migrationLockID int64 = 727241026113

var ErrUnavailable = errors.New("migration database is unavailable")

// Apply runs every embedded migration that is not recorded in
// qracon_schema_migrations. Each migration and its ledger entry commit in one
// transaction; an advisory lock serializes concurrent server startups.
func Apply(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return ErrUnavailable
	}

	if err := ensureLedger(ctx, db); err != nil {
		return err
	}

	files, err := fs.Glob(migrationFiles, "*.sql")
	if err != nil {
		return fmt.Errorf("list embedded migrations: %w", err)
	}
	if len(files) == 0 {
		return errors.New("no embedded migrations found")
	}
	for _, name := range files {
		content, err := migrationFiles.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read migration %q: %w", name, err)
		}
		if strings.TrimSpace(string(content)) == "" {
			return fmt.Errorf("migration %q is empty", name)
		}
		if err := applyOne(ctx, db, name, string(content)); err != nil {
			return err
		}
	}
	return nil
}

func ensureLedger(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration ledger setup: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("lock migration ledger setup: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS qracon_schema_migrations (
			version TEXT PRIMARY KEY,
			checksum BYTEA NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
		)`); err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration ledger setup: %w", err)
	}
	return nil
}

func applyOne(ctx context.Context, db *sql.DB, name, content string) error {
	statements, err := splitStatements(content)
	if err != nil {
		return fmt.Errorf("parse migration %q: %w", name, err)
	}
	if len(statements) == 0 {
		return fmt.Errorf("migration %q has no SQL statements", name)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %q: %w", name, err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("lock migration runner for %q: %w", name, err)
	}

	var storedChecksum []byte
	err = tx.QueryRowContext(ctx,
		`SELECT checksum FROM qracon_schema_migrations WHERE version = $1`, name,
	).Scan(&storedChecksum)
	if err == nil {
		checksum := sha256.Sum256([]byte(content))
		if !bytes.Equal(storedChecksum, checksum[:]) {
			return fmt.Errorf("migration %q differs from the version already applied", name)
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check migration %q: %w", name, err)
	}

	for index, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("execute migration %q statement %d: %w", name, index+1, err)
		}
	}
	checksum := sha256.Sum256([]byte(content))
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO qracon_schema_migrations(version, checksum) VALUES ($1, $2)`, name, checksum[:],
	); err != nil {
		return fmt.Errorf("record migration %q: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %q: %w", name, err)
	}
	return nil
}
