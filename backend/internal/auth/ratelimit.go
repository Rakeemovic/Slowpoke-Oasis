package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/netip"
	"time"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// Limits for failed logins and failed password recoveries per username
// (rule A6) and per client network (rule A11), and for registrations per
// client network.
const (
	maxFailedLogins     = 10
	loginWindow         = 15 * time.Minute
	maxFailedRecoveries = 5
	recoveryWindow      = time.Hour
	maxRegistrations    = 3
	registrationWindow  = 24 * time.Hour
	longestLimitWindow  = registrationWindow
)

// limiter counts events of one kind per key inside a sliding time window.
// Events live in the table rate_event, so counts survive a restart.
type limiter struct {
	db     *sql.DB
	kind   string
	max    int
	window time.Duration
}

// limiters holds every limit of the service.
type limiters struct {
	loginsByName, loginsByClient         limiter
	recoveriesByName, recoveriesByClient limiter
	registrationsByClient                limiter
}

func newLimiters(db *sql.DB) limiters {
	return limiters{
		loginsByName:          limiter{db, "login-name", maxFailedLogins, loginWindow},
		loginsByClient:        limiter{db, "login-client", maxFailedLogins, loginWindow},
		recoveriesByName:      limiter{db, "recovery-name", maxFailedRecoveries, recoveryWindow},
		recoveriesByClient:    limiter{db, "recovery-client", maxFailedRecoveries, recoveryWindow},
		registrationsByClient: limiter{db, "register-client", maxRegistrations, registrationWindow},
	}
}

// hashKey keeps names and addresses out of the database.
func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// blocked reports whether key has reached the limit within the window. An
// empty key (no client known) is never blocked.
func (l limiter) blocked(ctx context.Context, key string, now time.Time) (bool, error) {
	if key == "" {
		return false, nil
	}
	var n int
	err := l.db.QueryRowContext(ctx,
		`SELECT count(*) FROM rate_event WHERE kind = ? AND key = ? AND at > ?`,
		l.kind, hashKey(key), store.Timestamp(now.Add(-l.window)),
	).Scan(&n)
	return n >= l.max, err
}

// record counts one event for key.
func (l limiter) record(ctx context.Context, key string, now time.Time) error {
	if key == "" {
		return nil
	}
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO rate_event (kind, key, at) VALUES (?, ?, ?)`,
		l.kind, hashKey(key), store.Timestamp(now))
	return err
}

// reset forgets all events of key, for example after a successful login.
func (l limiter) reset(ctx context.Context, key string) error {
	_, err := l.db.ExecContext(ctx,
		`DELETE FROM rate_event WHERE kind = ? AND key = ?`, l.kind, hashKey(key))
	return err
}

// counted is a limiter together with the key it counts for.
type counted struct {
	limiter
	key string
}

// checkLimits returns ErrTooManyAttempts if any of the limits is reached.
func checkLimits(ctx context.Context, now time.Time, limits ...counted) error {
	for _, c := range limits {
		blocked, err := c.blocked(ctx, c.key, now)
		if err != nil {
			return err
		}
		if blocked {
			return ErrTooManyAttempts
		}
	}
	return nil
}

// recordAll counts one event in each of the limits.
func recordAll(ctx context.Context, now time.Time, limits ...counted) error {
	for _, c := range limits {
		if err := c.record(ctx, c.key, now); err != nil {
			return err
		}
	}
	return nil
}

type clientKey struct{}

// WithClient tells the service which address a request comes from, so the
// per-client limits (rule A11) apply. IPv6 addresses count per /64 network,
// because one connection usually owns the whole network. Loopback and
// private addresses are not limited: they are a home network or a reverse
// proxy that does not pass the client address on, and limiting them would
// put every user behind one counter.
func WithClient(ctx context.Context, addr netip.Addr) context.Context {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() {
		return ctx
	}
	key := addr.String()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		key = prefix.String()
	}
	return context.WithValue(ctx, clientKey{}, key)
}

// client returns the key set by WithClient, or "" if none is known.
func client(ctx context.Context) string {
	key, _ := ctx.Value(clientKey{}).(string)
	return key
}

// purgeRateEvents removes events older than every window.
func (s *Service) purgeRateEvents(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM rate_event WHERE at <= ?`, store.Timestamp(s.now().Add(-longestLimitWindow)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
