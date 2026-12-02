// Package store is the only package that talks SQL.
//
// Every method takes a context, so a request that is cancelled (client went
// away, server shutting down) also cancels its query.
package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"

	"github.com/lib/pq"
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// inTx runs fn inside a transaction: commit if it returns nil, roll back otherwise.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Postgres error codes this package cares about.
const (
	pgUniqueViolation = "23505"
	pgInvalidText     = "22P02" // e.g. a string that is not a UUID
)

func isPgCode(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}

// translate turns "no rows" and "malformed id" into NotFound. A malformed id
// can never match a row, so to the caller it is the same thing.
func translate(err error) error {
	if errors.Is(err, sql.ErrNoRows) || isPgCode(err, pgInvalidText) {
		return apperr.NotFound
	}
	return err
}

// likePattern escapes LIKE wildcards in user input so "100%" searches for the
// literal text instead of matching everything.
func likePattern(term string) string {
	var out []rune
	for _, r := range term {
		if r == '\\' || r == '%' || r == '_' {
			out = append(out, '\\')
		}
		out = append(out, r)
	}
	return "%" + string(out) + "%"
}
