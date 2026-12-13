// Package auth manages user accounts, password checks and login sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/store"
)

// SessionTTL is how long a login stays valid.
const SessionTTL = 30 * 24 * time.Hour

// Errors returned by the auth service. Callers can compare them with errors.Is.
var (
	ErrInvalidUsername    = errors.New("username must be 3 to 32 characters: lowercase letters, digits or underscore")
	ErrInvalidPassword    = errors.New("password must have between 8 and 256 characters")
	ErrUsernameTaken      = errors.New("username is already taken")
	ErrTooManyAttempts    = errors.New("too many attempts, please wait a while and try again")
	ErrInvalidCredentials = errors.New("wrong username or password")
	ErrUnauthenticated    = errors.New("not logged in or session expired")
	ErrWrongPassword      = errors.New("wrong password")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidWeekday     = errors.New("weekday must be between 1 (Monday) and 7 (Sunday)")
)

// Service handles registration, login, sessions and password recovery.
type Service struct {
	db     *sql.DB
	now    func() time.Time
	limits limiters
}

// New returns a Service backed by db.
func New(db *sql.DB) *Service {
	return &Service{
		db:     db,
		now:    time.Now,
		limits: newLimiters(db),
	}
}

// foldUsername brings a login name into the form it is stored and compared in.
func foldUsername(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// normalizeUsername lowercases and checks a login name.
// Only ASCII letters, digits and underscores are allowed.
func normalizeUsername(name string) (string, error) {
	u := foldUsername(name)
	if l := utf8.RuneCountInString(u); l < 3 || l > 32 {
		return "", ErrInvalidUsername
	}
	for _, c := range u {
		allowed := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
		if !allowed {
			return "", ErrInvalidUsername
		}
	}
	return u, nil
}

// validatePassword checks the length of a new password.
func validatePassword(password string) error {
	if l := utf8.RuneCountInString(password); l < 8 || l > 256 {
		return ErrInvalidPassword
	}
	return nil
}

// Register creates an account and returns the new user ID and its recovery
// code. The code is the only way to reset a forgotten password, and it is not
// stored in readable form, so the caller must show it to the user now.
// The display name defaults to the username. setupData may be nil; otherwise
// it runs in the same transaction as the user insert, so the account and its
// starting data (such as the personal ledger) exist together or not at all.
func (s *Service) Register(ctx context.Context, username, password, displayName string, setupData UserDataFunc) (userID, recoveryCode string, err error) {
	u, err := normalizeUsername(username)
	if err != nil {
		return "", "", err
	}
	if err := validatePassword(password); err != nil {
		return "", "", err
	}
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = u
	}
	// Every valid attempt counts, taken names too, so that names cannot be
	// probed from one network without limit (rule A11).
	now := s.now()
	perClient := counted{s.limits.registrationsByClient, client(ctx)}
	if err := checkLimits(ctx, now, perClient); err != nil {
		return "", "", err
	}
	if err := recordAll(ctx, now, perClient); err != nil {
		return "", "", err
	}

	// Hashed before the transaction: Argon2id takes a moment, and the
	// database should not wait for it.
	passwordHash := hashPassword(password)
	recoveryCode, recoveryHash := newRecoveryCode()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback() // no effect after a successful Commit

	id := store.NewID()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO user (id, name, username, password_hash, recovery_hash, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, name, u, passwordHash, recoveryHash, store.Timestamp(now),
	)
	if store.IsUniqueViolation(err) {
		return "", "", ErrUsernameTaken
	}
	if err != nil {
		return "", "", err
	}
	if setupData != nil {
		if err := setupData(ctx, tx, id); err != nil {
			return "", "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return id, recoveryCode, nil
}

// Login checks the credentials and returns a new session token.
// Wrong usernames and wrong passwords produce the same error.
func (s *Service) Login(ctx context.Context, username, password string) (string, error) {
	u := foldUsername(username)
	now := s.now()
	limits := s.loginLimits(ctx, u)
	// Checked for every name, known or not, so the limit reveals nothing.
	if err := checkLimits(ctx, now, limits...); err != nil {
		return "", err
	}

	var userID string
	var hash sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, password_hash FROM user WHERE lower(username) = ?`, u,
	).Scan(&userID, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		verifyPassword(password, dummyHash) // equalize the response time
		return "", failed(recordAll(ctx, now, limits...), ErrInvalidCredentials)
	}
	if err != nil {
		return "", err
	}
	if !hash.Valid || !verifyPassword(password, hash.String) {
		return "", failed(recordAll(ctx, now, limits...), ErrInvalidCredentials)
	}
	// Only the name is cleared: logging into one's own account must not
	// reset the count of the network.
	if err := s.limits.loginsByName.reset(ctx, u); err != nil {
		return "", err
	}
	return s.CreateSession(ctx, userID)
}

// loginLimits are the limits a failed login counts towards.
func (s *Service) loginLimits(ctx context.Context, username string) []counted {
	return []counted{{s.limits.loginsByName, username}, {s.limits.loginsByClient, client(ctx)}}
}

// failed returns the error of recording a failure if there is one, else want.
func failed(recordErr, want error) error {
	if recordErr != nil {
		return recordErr
	}
	return want
}

// CreateSession starts a session for a user and returns the token.
// The token is shown to the client once; only its hash is stored.
func (s *Service) CreateSession(ctx context.Context, userID string) (string, error) {
	token := newToken()
	now := s.now()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO session (token_hash, user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)`,
		hashToken(token), userID, store.Timestamp(now), store.Timestamp(now.Add(SessionTTL)),
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

// UserForToken returns the user ID for a valid, unexpired token.
func (s *Service) UserForToken(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrUnauthenticated
	}
	var userID string
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id FROM session
		WHERE token_hash = ? AND expires_at > ?`,
		hashToken(token), store.Timestamp(s.now()),
	).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUnauthenticated
	}
	if err != nil {
		return "", err
	}
	return userID, nil
}

// Logout ends the session of a token. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM session WHERE token_hash = ?`, hashToken(token))
	return err
}

// FindUserID returns the ID of the user with the given username.
func (s *Service) FindUserID(ctx context.Context, username string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM user WHERE lower(username) = ?`, foldUsername(username),
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	}
	return id, err
}

// Profile is what a user may see about their own account.
type Profile struct {
	UserID      string
	Username    string
	DisplayName string
	// ReviewWeekday is the day of the weekly reflection, 1 (Monday) to 7 (rule W1).
	ReviewWeekday int
}

// Profile returns the account details of a user.
func (s *Service) Profile(ctx context.Context, userID string) (Profile, error) {
	p := Profile{UserID: userID}
	err := s.db.QueryRowContext(ctx,
		`SELECT username, name, review_weekday FROM user WHERE id = ?`, userID,
	).Scan(&p.Username, &p.DisplayName, &p.ReviewWeekday)
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, ErrUnauthenticated
	}
	return p, err
}

// SetReviewWeekday chooses the day of the weekly reflection as an ISO
// weekday, 1 (Monday) to 7 (Sunday).
func (s *Service) SetReviewWeekday(ctx context.Context, userID string, weekday int) error {
	if weekday < 1 || weekday > 7 {
		return ErrInvalidWeekday
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE user SET review_weekday = ? WHERE id = ?`, weekday, userID)
	return err
}

// PurgeExpired removes sessions that are no longer valid and rate-limit
// events older than every window. It returns how many sessions were removed.
func (s *Service) PurgeExpired(ctx context.Context) (int64, error) {
	if _, err := s.purgeRateEvents(ctx); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM session WHERE expires_at <= ?`, store.Timestamp(s.now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// checkPassword confirms the current password of a logged-in user before a
// sensitive change. Wrong guesses count towards the login limit of the
// account, so a stolen session cannot be used to try passwords without limit.
func (s *Service) checkPassword(ctx context.Context, userID, password string) error {
	var username sql.NullString
	var hash sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT username, password_hash FROM user WHERE id = ?`, userID,
	).Scan(&username, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnauthenticated
	}
	if err != nil {
		return err
	}
	// Only the name counts: the user is logged in, and the change password
	// form must not lock out others on the same network.
	byName := counted{s.limits.loginsByName, foldUsername(username.String)}
	now := s.now()
	if err := checkLimits(ctx, now, byName); err != nil {
		return err
	}
	if !hash.Valid || !verifyPassword(password, hash.String) {
		return failed(recordAll(ctx, now, byName), ErrWrongPassword)
	}
	return nil
}

// ChangePassword sets a new password after checking the current one. All
// other logins of the account end; the session in keepToken stays, so the
// user does not have to log in again on the device they are using. The
// recovery code stays the same.
func (s *Service) ChangePassword(ctx context.Context, userID, keepToken, currentPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	if err := s.checkPassword(ctx, userID, currentPassword); err != nil {
		return err
	}
	newHash := hashPassword(newPassword)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after a successful Commit

	if _, err := tx.ExecContext(ctx,
		`UPDATE user SET password_hash = ? WHERE id = ?`, newHash, userID,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM session WHERE user_id = ? AND token_hash != ?`, userID, hashToken(keepToken),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// UserDataFunc creates or removes what a user owns outside the auth tables.
// It runs inside the transaction that creates or deletes the account.
type UserDataFunc func(ctx context.Context, tx *sql.Tx, userID string) error

// DeleteAccount removes a user after checking the password. removeData runs in
// the same transaction as the user deletion, so either all data is removed or
// nothing is. Sessions are removed by the database cascade.
func (s *Service) DeleteAccount(ctx context.Context, userID, password string, removeData UserDataFunc) error {
	if err := s.checkPassword(ctx, userID, password); err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // no effect after a successful Commit

	if err := removeData(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user WHERE id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// hashToken returns the SHA-256 hash of a token. Tokens are random and
// long, so a fast hash is sufficient here.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newToken returns 32 random bytes, encoded for use in a URL or a header.
func newToken() string {
	raw := make([]byte, 32)
	rand.Read(raw) // never fails: crypto/rand aborts the program instead
	return base64.RawURLEncoding.EncodeToString(raw)
}
