// Package dbtest opens the throwaway PostgreSQL used by the database tests and serialises them: the tests change
// shared rows such as the scoring cutoff, and `go test ./...` runs packages in parallel.
package dbtest

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"qracon-orienteering/server/migrations"
)

const lockKey = 7_026_1224 // any constant not used by the application's own advisory locks

// Open returns a migrated database from the environment variable env, holding a session lock until the test ends.
// The test is skipped when env is unset.
func Open(t *testing.T, env string) *sql.DB {
	t.Helper()
	url := os.Getenv(env)
	if url == "" {
		t.Skip(env + " not set")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey)
		conn.Close()
		db.Close()
	})
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}
