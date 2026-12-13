package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"
)

func TestLoginIsBlockedAfterTenFailuresAndUnblocksLater(t *testing.T) {
	s, clock := newClockService(t)
	ctx := context.Background()
	if _, _, err := s.Register(ctx, "bob", "correct horse battery", "", nil); err != nil {
		t.Fatalf("register: %v", err)
	}

	for i := 0; i < maxFailedLogins; i++ {
		if _, err := s.Login(ctx, "bob", "wrong password"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d: got %v, want ErrInvalidCredentials", i+1, err)
		}
	}
	// Even the right password is refused while the block lasts.
	if _, err := s.Login(ctx, "bob", "correct horse battery"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}

	*clock = clock.Add(loginWindow + time.Minute)
	if _, err := s.Login(ctx, "bob", "correct horse battery"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestSuccessfulLoginResetsTheFailureCount(t *testing.T) {
	s, _ := newClockService(t)
	ctx := context.Background()
	if _, _, err := s.Register(ctx, "bob", "correct horse battery", "", nil); err != nil {
		t.Fatalf("register: %v", err)
	}
	for i := 0; i < maxFailedLogins-1; i++ {
		s.Login(ctx, "bob", "wrong password")
	}
	if _, err := s.Login(ctx, "bob", "correct horse battery"); err != nil {
		t.Fatalf("login: %v", err)
	}
	for i := 0; i < maxFailedLogins-1; i++ {
		s.Login(ctx, "bob", "wrong password")
	}
	if _, err := s.Login(ctx, "bob", "wrong password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials, the count should have restarted", err)
	}
}

func TestRecoveryIsBlockedAfterFiveFailuresAndUnblocksLater(t *testing.T) {
	s, clock := newClockService(t)
	ctx := context.Background()
	_, code, err := s.Register(ctx, "bob", "correct horse battery", "", nil)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	for i := 0; i < maxFailedRecoveries; i++ {
		if _, err := s.Recover(ctx, "bob", "wrong words", "new password 1"); !errors.Is(err, ErrInvalidRecovery) {
			t.Fatalf("failure %d: got %v, want ErrInvalidRecovery", i+1, err)
		}
	}
	// Even the right code is refused while the block lasts.
	if _, err := s.Recover(ctx, "bob", code, "new password 1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}

	// The limit also applies to unknown names, so it reveals nothing.
	for i := 0; i < maxFailedRecoveries; i++ {
		s.Recover(ctx, "nobody", "wrong words", "new password 1")
	}
	if _, err := s.Recover(ctx, "nobody", "wrong words", "new password 1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("unknown name: got %v, want ErrTooManyAttempts", err)
	}

	*clock = clock.Add(recoveryWindow + time.Minute)
	if _, err := s.Recover(ctx, "bob", code, "new password 1"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestWrongCurrentPasswordCountsTowardsTheLoginLimit(t *testing.T) {
	s, _ := newClockService(t)
	ctx := context.Background()
	userID, _, err := s.Register(ctx, "bob", "correct horse battery", "", nil)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	for i := 0; i < maxFailedLogins; i++ {
		if err := s.ChangePassword(ctx, userID, "", "wrong password", "new password 1"); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("failure %d: got %v, want ErrWrongPassword", i+1, err)
		}
	}
	if err := s.ChangePassword(ctx, userID, "", "correct horse battery", "new password 1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.Login(ctx, "bob", "correct horse battery"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("login: got %v, want ErrTooManyAttempts", err)
	}
}

// newClockService returns a service with a clock the test controls.
func newClockService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	_, s := newService(t)
	clock := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	return s, &clock
}

// fromClient returns a context for requests from addr.
func fromClient(addr string) context.Context {
	return WithClient(context.Background(), netip.MustParseAddr(addr))
}

func TestLoginIsBlockedPerClientAcrossNames(t *testing.T) {
	s, clock := newClockService(t)
	ctx := fromClient("203.0.113.7")
	registerBob(t, s)

	for i := 0; i < maxFailedLogins; i++ {
		s.Login(ctx, fmt.Sprintf("guess%d", i), "wrong password")
	}
	if _, err := s.Login(ctx, "bob", "correct horse battery"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("same client: got %v, want ErrTooManyAttempts", err)
	}
	if _, err := s.Login(fromClient("203.0.113.8"), "bob", "correct horse battery"); err != nil {
		t.Fatalf("other client: %v", err)
	}

	*clock = clock.Add(loginWindow + time.Minute)
	if _, err := s.Login(ctx, "bob", "correct horse battery"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestSuccessfulLoginKeepsTheClientCount(t *testing.T) {
	s, _ := newClockService(t)
	ctx := fromClient("203.0.113.7")
	registerBob(t, s)
	for i := 0; i < maxFailedLogins-1; i++ {
		s.Login(ctx, "alice", "wrong password")
	}
	if _, err := s.Login(ctx, "bob", "correct horse battery"); err != nil {
		t.Fatalf("login: %v", err)
	}
	s.Login(ctx, "alice", "wrong password")
	if _, err := s.Login(ctx, "bob", "correct horse battery"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}
}

func TestRecoveryIsBlockedPerClient(t *testing.T) {
	s, _ := newClockService(t)
	ctx := fromClient("203.0.113.7")
	for i := 0; i < maxFailedRecoveries; i++ {
		s.Recover(ctx, fmt.Sprintf("guess%d", i), "wrong words", "new password 1")
	}
	if _, err := s.Recover(ctx, "someone", "wrong words", "new password 1"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}
}

func TestRegistrationsAreLimitedPerClientIncludingTakenNames(t *testing.T) {
	s, clock := newClockService(t)
	ctx := fromClient("2001:db8:1:2::1")
	register := func(ctx context.Context, name string) error {
		_, _, err := s.Register(ctx, name, "correct horse battery", "", nil)
		return err
	}
	if err := register(ctx, "bob"); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := register(ctx, "bob"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("got %v, want ErrUsernameTaken", err)
	}
	// Invalid input does not count.
	if err := register(ctx, "x"); !errors.Is(err, ErrInvalidUsername) {
		t.Fatalf("got %v, want ErrInvalidUsername", err)
	}
	if err := register(ctx, "carol"); err != nil {
		t.Fatalf("third: %v", err)
	}
	// Another address of the same /64 network shares the count.
	if err := register(fromClient("2001:db8:1:2::99"), "dave"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("same network: got %v, want ErrTooManyAttempts", err)
	}
	if err := register(fromClient("2001:db8:1:3::1"), "dave"); err != nil {
		t.Fatalf("other network: %v", err)
	}
	*clock = clock.Add(registrationWindow + time.Minute)
	if err := register(ctx, "erin"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestLocalClientsAreNotLimited(t *testing.T) {
	s, _ := newClockService(t)
	for i, addr := range []string{"127.0.0.1", "192.168.1.5", "10.0.0.2", "::1", "fd00::1"} {
		ctx := fromClient(addr)
		for j := 0; j <= maxRegistrations; j++ {
			if _, _, err := s.Register(ctx, fmt.Sprintf("user%d_%d", i, j), "correct horse battery", "", nil); err != nil {
				t.Fatalf("%s, registration %d: %v", addr, j+1, err)
			}
		}
	}
}

func TestLimitsSurviveARestart(t *testing.T) {
	db, s := newService(t)
	clock := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	for i := 0; i < maxFailedLogins; i++ {
		s.Login(context.Background(), "bob", "wrong password")
	}

	restarted := New(db)
	restarted.now = s.now
	if _, err := restarted.Login(context.Background(), "bob", "wrong password"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("got %v, want ErrTooManyAttempts", err)
	}
}

func TestRateEventsStoreNoReadableKeysAndArePurged(t *testing.T) {
	db, s := newService(t)
	clock := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	s.Login(fromClient("203.0.113.7"), "bob", "wrong password")

	var leaks int
	db.QueryRow(`SELECT count(*) FROM rate_event WHERE key IN ('bob', '203.0.113.7')`).Scan(&leaks)
	if leaks != 0 {
		t.Fatalf("%d events store a readable key", leaks)
	}

	clock = clock.Add(longestLimitWindow)
	if _, err := s.PurgeExpired(context.Background()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	var left int
	db.QueryRow(`SELECT count(*) FROM rate_event`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d events left after the purge", left)
	}
}
