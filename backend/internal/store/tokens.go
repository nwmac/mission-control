package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// GitHub tokens are stored encrypted (AES-256-GCM) with a key that is not in the database,
// so a copy of the database file is not enough to use them.

var (
	ErrNoKey = errors.New("no key to encrypt tokens with")
	// ErrUnreadable: stored with another key, so it has to be entered again.
	ErrUnreadable = errors.New("the stored token cannot be decrypted")
)

// Token describes a token. It deliberately has no field for the secret.
type Token struct {
	Name      string    `json:"name"`
	Login     string    `json:"login"`  // whose token it is, if GitHub says so
	Scopes    string    `json:"scopes"` // classic tokens only
	Readable  bool      `json:"readable"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SetTokenKey sets the encryption key. Any length; it should be random.
func (s *Store) SetTokenKey(key []byte) error {
	sum := sha256.Sum256(key)
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return err
	}
	s.aead, err = cipher.NewGCM(block)
	return err
}

// The name is authenticated too: a secret cannot be moved to another token's row.
func aad(name string) []byte { return []byte("github-token:" + strings.ToLower(name)) }

func (s *Store) seal(name, secret string) ([]byte, error) {
	if s.aead == nil {
		return nil, ErrNoKey
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, []byte(secret), aad(name)), nil
}

func (s *Store) unseal(name string, sealed []byte) (string, error) {
	if s.aead == nil || len(sealed) < s.aead.NonceSize() {
		return "", ErrUnreadable
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], aad(name))
	if err != nil {
		return "", ErrUnreadable
	}
	return string(plain), nil
}

func (s *Store) CreateToken(ctx context.Context, name, secret, login, scopes string) error {
	sealed, err := s.seal(name, secret)
	if err != nil {
		return err
	}
	n := now()
	_, err = s.db.ExecContext(ctx, `INSERT INTO tokens (name, secret, login, scopes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		name, sealed, login, scopes, n, n)
	if isUniqueViolation(err) {
		return ErrDuplicate
	}
	return err
}

// ReplaceToken swaps the secret of an existing token.
func (s *Store) ReplaceToken(ctx context.Context, name, secret, login, scopes string) error {
	sealed, err := s.seal(name, secret)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE tokens SET secret = ?, login = ?, scopes = ?, updated_at = max(?, updated_at + 1) WHERE name = ?`,
		sealed, login, scopes, now(), name)
	return changedOne(res, err)
}

func (s *Store) DeleteToken(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tokens WHERE name = ?`, name)
	return changedOne(res, err)
}

func changedOne(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListTokens(ctx context.Context) ([]Token, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, secret, login, scopes, created_at, updated_at FROM tokens ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		var t Token
		var sealed []byte
		var created, updated int64
		if err := rows.Scan(&t.Name, &sealed, &t.Login, &t.Scopes, &created, &updated); err != nil {
			return nil, err
		}
		_, err := s.unseal(t.Name, sealed)
		t.Readable = err == nil
		t.CreatedAt, t.UpdatedAt = fromMS(created), fromMS(updated)
		out = append(out, t)
	}
	return out, rows.Err()
}

// TokenRevision changes whenever the token does. ErrNotFound if there is no such token.
func (s *Store) TokenRevision(ctx context.Context, name string) (int64, error) {
	var rev int64
	err := s.db.QueryRowContext(ctx, `SELECT updated_at FROM tokens WHERE name = ?`, name).Scan(&rev)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return rev, err
}

// TokenSecret is for calling GitHub only; it must never reach an API response or a log.
func (s *Store) TokenSecret(ctx context.Context, name string) (string, error) {
	var stored string
	var sealed []byte
	err := s.db.QueryRowContext(ctx, `SELECT name, secret FROM tokens WHERE name = ?`, name).Scan(&stored, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return s.unseal(stored, sealed)
}

// SetProjectToken records which token, in which revision, the project is synced with.
func (s *Store) SetProjectToken(ctx context.Context, id int64, name string, revision int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET token_name = ?, token_rev = ? WHERE id = ?`, name, revision, id)
	return err
}
