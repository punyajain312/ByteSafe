package db

import (
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"sort"
)

// Migrate applies every *.up.sql file that has not been applied yet, in
// filename order, and records each one in the schema_migrations table.
//
// Each file runs in its own transaction together with the insert that records
// it, so a migration is either fully applied and recorded, or not at all.
func Migrate(database *sql.DB, files fs.FS) error {
	// An advisory lock makes two servers starting at the same time take turns
	// instead of both trying to create the same tables.
	const lockID = 727274
	if _, err := database.Exec(`SELECT pg_advisory_lock($1)`, lockID); err != nil {
		return err
	}
	defer database.Exec(`SELECT pg_advisory_unlock($1)`, lockID)

	if _, err := database.Exec(`
        CREATE TABLE IF NOT EXISTS schema_migrations (
            name TEXT PRIMARY KEY,
            applied_at TIMESTAMP NOT NULL DEFAULT NOW()
        )`); err != nil {
		return err
	}

	names, err := fs.Glob(files, "*.up.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		var done bool
		if err := database.QueryRow(
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name,
		).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}

		body, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		tx, err := database.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		log.Printf("applied migration %s", name)
	}
	return nil
}
