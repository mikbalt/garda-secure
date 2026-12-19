package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// insertOrGet is the one write path of every tablet create (TAQ-77). insert
// runs `INSERT ... ON CONFLICT (id) DO NOTHING RETURNING ...`; when it
// returns no row, the id is taken and get loads the row stored under it. A
// retry, or a parallel write that lost the race, gets the original row and
// created=false. No SELECT before the INSERT, so there is no window between
// a lookup and the write. The caller's INSERT must say ON CONFLICT (id) DO NOTHING.
func insertOrGet[T any](op string, clientID *string, insert func() (T, error), get func(id string) (*T, error)) (*T, bool, error) {
	out, err := insert()
	if err == nil {
		return &out, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) || clientID == nil {
		return nil, false, fmt.Errorf("%s: %w", op, err)
	}
	existing, err := get(*clientID)
	return existing, false, err
}
