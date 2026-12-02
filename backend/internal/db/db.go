package db

import (
	"database/sql"
	"time"

	_ "github.com/lib/pq"
)

// Connect opens a connection pool to Postgres and checks it is reachable.
func Connect(dsn string) (*sql.DB, error) {
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}

	// Small hosted databases allow only a few connections; stay well under.
	database.SetMaxOpenConns(10)
	database.SetMaxIdleConns(5)
	database.SetConnMaxLifetime(30 * time.Minute)

	if err := database.Ping(); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}
