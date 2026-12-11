package shopping

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Errors for shopping trips.
var (
	ErrTripNotFound = errors.New("no shopping trip in progress")
	ErrTripOpen     = errors.New("a shopping trip is already in progress; finish or cancel it first")
	ErrNoTripLists  = errors.New("a shopping trip needs at least one list")
)

// Trip is a user's open shopping trip (rule B1).
type Trip struct {
	ID        string
	StartedAt string
	Lists     []TripList
}

// TripList is a list shopped in a trip. HouseholdID is empty for a personal
// list.
type TripList struct {
	ID          string
	Name        string
	HouseholdID string
}

// StartTrip opens a trip of the user with the given lists and returns its ID
// (rule B1). Every list must be active and one the user may use: their own or
// one of their households. Others answer ErrListNotFound, as elsewhere (S1).
func (s *Store) StartTrip(ctx context.Context, userID string, listIDs []string, now time.Time) (string, error) {
	slices.Sort(listIDs)
	listIDs = slices.Compact(listIDs)
	if len(listIDs) == 0 {
		return "", ErrNoTripLists
	}
	id := store.NewID()
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := openTripID(ctx, tx, userID); err == nil {
			return ErrTripOpen
		} else if !errors.Is(err, ErrTripNotFound) {
			return err
		}
		for _, listID := range listIDs {
			var archived bool
			err := tx.QueryRowContext(ctx, `
				SELECT archived_at IS NOT NULL FROM shopping_list
				WHERE id = ? AND (user_id = ? OR household_id IN
					(SELECT household_id FROM household_member WHERE user_id = ?))`,
				listID, userID, userID).Scan(&archived)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrListNotFound
			}
			if err != nil {
				return err
			}
			if archived {
				return ErrListArchived
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO shopping_trip (id, user_id, started_at) VALUES (?, ?, ?)`,
			id, userID, store.Timestamp(now)); err != nil {
			return err
		}
		for _, listID := range listIDs {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO shopping_trip_list (trip_id, list_id) VALUES (?, ?)`, id, listID); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// OpenTrip returns the user's open trip, or ErrTripNotFound. A trip does not
// expire.
func (s *Store) OpenTrip(ctx context.Context, userID string) (Trip, error) {
	var trip Trip
	err := store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx,
			`SELECT id, started_at FROM shopping_trip WHERE user_id = ? AND finished_at IS NULL`,
			userID).Scan(&trip.ID, &trip.StartedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrTripNotFound
		}
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT l.id, l.name, coalesce(l.household_id, '')
			FROM shopping_trip_list tl JOIN shopping_list l ON l.id = tl.list_id
			WHERE tl.trip_id = ?
			ORDER BY l.household_id IS NULL, lower(l.name), l.id`, trip.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		trip.Lists = []TripList{}
		for rows.Next() {
			var l TripList
			if err := rows.Scan(&l.ID, &l.Name, &l.HouseholdID); err != nil {
				return err
			}
			trip.Lists = append(trip.Lists, l)
		}
		return rows.Err()
	})
	return trip, err
}

// CancelTrip ends the user's open trip without booking (rule B3): the items in
// the user's cart go back to open, items the user added during the trip lose
// their mark (B2), and the trip is deleted.
func (s *Store) CancelTrip(ctx context.Context, userID string) error {
	return store.InTx(ctx, s.db, func(tx *sql.Tx) error {
		tripID, err := openTripID(ctx, tx, userID)
		if err != nil {
			return err
		}
		statements := []string{
			`UPDATE shopping_item SET state = 'open', in_cart_by = NULL
			 WHERE in_cart_by = ? AND list_id IN (SELECT list_id FROM shopping_trip_list WHERE trip_id = ?)`,
			`UPDATE shopping_item SET added_during_trip = 0
			 WHERE added_by = ? AND list_id IN (SELECT list_id FROM shopping_trip_list WHERE trip_id = ?)`,
		}
		for _, q := range statements {
			if _, err := tx.ExecContext(ctx, q, userID, tripID); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM shopping_trip WHERE id = ?`, tripID)
		return err
	})
}

// openTripID returns the ID of the user's open trip, or ErrTripNotFound.
func openTripID(ctx context.Context, tx *sql.Tx, userID string) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM shopping_trip WHERE user_id = ? AND finished_at IS NULL`, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTripNotFound
	}
	return id, err
}

// onTrip reports whether the user shops the list in an open trip.
func onTrip(ctx context.Context, tx *sql.Tx, userID, listID string) (bool, error) {
	var shopping bool
	err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM shopping_trip t
			JOIN shopping_trip_list tl ON tl.trip_id = t.id
			WHERE t.user_id = ? AND t.finished_at IS NULL AND tl.list_id = ?)`,
		userID, listID).Scan(&shopping)
	return shopping, err
}
