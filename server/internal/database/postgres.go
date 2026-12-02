// Package database provides the server's PostgreSQL connection pool.
package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var ErrInvalidPostgresURL = errors.New("database URL must use postgres or postgresql scheme")
var ErrPostgresPoolOpen = errors.New("could not open PostgreSQL pool")
var ErrPostgresUnavailable = errors.New("could not verify PostgreSQL connection")

// Open creates and verifies a PostgreSQL connection pool. The caller owns the
// returned pool and must close it when the server shuts down.
func Open(ctx context.Context, connectionURL string) (*sql.DB, error) {
	connectionURL = strings.TrimSpace(connectionURL)
	if connectionURL == "" {
		return nil, errors.New("database URL is required")
	}

	parsed, err := url.Parse(connectionURL)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return nil, ErrInvalidPostgresURL
	}

	db, err := sql.Open("pgx", connectionURL)
	if err != nil {
		// Driver parse errors can contain the complete connection URL, including
		// credentials supplied in query parameters. Never return them to logs.
		return nil, ErrPostgresPoolOpen
	}
	db.SetMaxOpenConns(30)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, ErrPostgresUnavailable
	}
	return db, nil
}
