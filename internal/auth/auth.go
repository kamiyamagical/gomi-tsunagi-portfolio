package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrUnauthorized = errors.New("unauthorized")

const Iterations = 600000
const Lifetime = 8 * time.Hour

type Account struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type Store struct{ DB *sql.DB }

func Token() string { return hex.EncodeToString(random(32)) }
func random(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}
func Digest(s string) string   { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func CSRF(token string) string { return Digest("csrf:" + token) }
func Hash(password string) (string, error) {
	if len(password) < 12 || len(password) > 256 {
		return "", errors.New("password must be 12-256 bytes")
	}
	salt := random(16)
	key, err := pbkdf2.Key(sha256.New, password, salt, Iterations, 32)
	return fmt.Sprintf("pbkdf2-sha256$600000$%x$%x", salt, key), err
}
func Verify(password, hash string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || parts[1] != "600000" || len(password) > 256 {
		return false
	}
	salt, e := hex.DecodeString(parts[2])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := hex.DecodeString(parts[3])
	if e != nil || len(want) != 32 {
		return false
	}
	got, e := pbkdf2.Key(sha256.New, password, salt, Iterations, 32)
	return e == nil && subtle.ConstantTimeCompare(got, want) == 1
}
func (s Store) Login(ctx context.Context, name, password string, now time.Time) (Account, string, error) {
	var a Account
	var hash sql.NullString
	var active bool
	err := s.DB.QueryRowContext(ctx, "SELECT id,display_name,role,password_hash,active FROM accounts WHERE login_name=?", name).Scan(&a.ID, &a.Name, &a.Role, &hash, &active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return a, "", err
	}
	// Unknown accounts also pay the KDF cost.
	if !hash.Valid {
		_, _ = pbkdf2.Key(sha256.New, password, make([]byte, 16), Iterations, 32)
		return a, "", ErrUnauthorized
	}
	if !Verify(password, hash.String) || !active {
		return a, "", ErrUnauthorized
	}
	token := Token()
	_, err = s.DB.ExecContext(ctx, "INSERT INTO sessions (token_hash,account_id,created_at,expires_at) VALUES (?,?,?,?)", Digest(token), a.ID, now.UTC(), now.Add(Lifetime).UTC())
	return a, token, err
}
func (s Store) Session(ctx context.Context, token string, now time.Time) (Account, error) {
	var a Account
	if len(token) != 64 {
		return a, ErrUnauthorized
	}
	err := s.DB.QueryRowContext(ctx, `SELECT a.id,a.display_name,a.role FROM sessions s JOIN accounts a ON a.id=s.account_id
 WHERE s.token_hash=? AND s.revoked=FALSE AND s.expires_at>? AND a.active=TRUE`, Digest(token), now.UTC()).Scan(&a.ID, &a.Name, &a.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrUnauthorized
	}
	return a, err
}
func (s Store) Logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE sessions SET revoked=TRUE WHERE token_hash=?", Digest(token))
	return err
}
