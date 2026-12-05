package store

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// DateLayout is the format of all calendar dates: YYYY-MM-DD.
const DateLayout = "2006-01-02"

// RetentionDays is how long soft-deleted rows stay restorable before the
// cleanup job removes them for good (rules X10, Q7).
const RetentionDays = 30

// NewID returns a random 128-bit identifier as hex.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b) // never fails: crypto/rand aborts the program instead
	return hex.EncodeToString(b)
}

// Timestamp formats a point in time the way it is stored: RFC 3339 in UTC.
// All stored timestamps share this format, so string order is time order.
func Timestamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

// RetentionCutoff returns the timestamp before which soft-deleted rows are
// no longer kept.
func RetentionCutoff(now time.Time) string {
	return Timestamp(now.AddDate(0, 0, -RetentionDays))
}

// ValidDate reports whether s is a calendar date in the format YYYY-MM-DD.
func ValidDate(s string) bool {
	_, err := time.Parse(DateLayout, s)
	return err == nil
}

// NullIfEmpty maps an empty string to SQL NULL.
func NullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// PageClause returns the LIMIT/OFFSET part of a list query and its
// arguments. A limit of 0 means "everything", so there is no clause.
func PageClause(limit, offset int) (string, []any) {
	if limit <= 0 {
		return "", nil
	}
	return ` LIMIT ? OFFSET ?`, []any{limit, offset}
}
