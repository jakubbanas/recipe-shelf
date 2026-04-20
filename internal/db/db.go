package db

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schemaSQL string

// Open opens the SQLite database, applies the schema, and resets any recipes
// stuck in 'processing' state (crash recovery). It creates the database file
// and its parent directory if they do not already exist.
func Open(dsn string) (*sqlx.DB, error) {
	if dir := filepath.Dir(dsn); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	// Embed pragmas in the DSN so they apply to every connection the pool opens.
	// busy_timeout makes writers wait up to 10s instead of failing immediately.
	dsnWithPragmas := dsn + "?_journal_mode=WAL&_busy_timeout=10000&_foreign_keys=on"
	db, err := sqlx.Connect("sqlite3", dsnWithPragmas)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	// SQLite only supports one concurrent writer; serialise through one connection
	// so the pool never produces a second writer that races and deadlocks.
	db.SetMaxOpenConns(1)

	if err := applySchema(db); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}

	if err := resetOrphanedJobs(db); err != nil {
		return nil, fmt.Errorf("reset orphaned jobs: %w", err)
	}

	return db, nil
}

func applySchema(db *sqlx.DB) error {
	for _, stmt := range strings.Split(schemaSQL, ";") {
		if stmt = strings.TrimSpace(stmt); stmt == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("execute schema: %w", err)
		}
	}
	log.Println("database: schema up to date")
	return nil
}

// resetOrphanedJobs requeues any recipes left in 'processing' state, which
// can happen if the server crashed mid-extraction.
func resetOrphanedJobs(db *sqlx.DB) error {
	result, err := db.Exec(`
		UPDATE recipes
		SET status = 'queued', error_message = NULL,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		WHERE status = 'processing'
	`)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n > 0 {
		log.Printf("startup: requeued %d orphaned processing recipes", n)
	}
	return nil
}
