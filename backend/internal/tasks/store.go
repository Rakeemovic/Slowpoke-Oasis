// Package tasks contains the business rules for personal tasks ("quests" in
// game mode), their subtasks and categories and routines (rules Q1-Q27).
package tasks

import (
	"context"
	"database/sql"
	"errors"
)

// Store persists tasks and task categories.
type Store struct {
	db *sql.DB
}

// New returns a Store backed by db.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// inTx runs fn in a database transaction. The transaction is committed if fn
// returns nil and rolled back otherwise. The database has a single
// connection, so fn must only use tx, never s.db.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after a successful Commit

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// requireAffected returns notFound if a statement changed no rows.
func requireAffected(res sql.Result, notFound error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound
	}
	return nil
}

// orNotFound turns "no rows" into notFound and leaves other errors as they are.
func orNotFound(err, notFound error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return notFound
	}
	return err
}

// RemoveUserData permanently removes a user's tasks and task categories, as
// part of deleting the account in tx (rule Q11), and their routines and rest
// weeks.
func RemoveUserData(ctx context.Context, tx *sql.Tx, userID string) error {
	for _, q := range []string{
		`DELETE FROM task WHERE user_id = ? AND household_id IS NULL`,
		`DELETE FROM routine WHERE user_id = ?`,
		`DELETE FROM rest_week WHERE user_id = ?`,
		`DELETE FROM weekly_rest WHERE user_id = ?`,
		`DELETE FROM task_category WHERE user_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return err
		}
	}
	return nil
}
