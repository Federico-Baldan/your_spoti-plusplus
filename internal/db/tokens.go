package db

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The Spotify tokens of the users table are encrypted with AES-GCM under a key
// derived from SESSION_KEY, and bound to their account and column. A database
// dump alone gives no access to anybody's Spotify account.

const sealedPrefix = "enc:v1:"

var tokenCipher atomic.Pointer[cipher.AEAD]

// SetTokenKey derives the key of the Spotify tokens from secret (SESSION_KEY).
// Call it before users are stored or read.
func SetTokenKey(secret string) {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "your_spoti++ spotify tokens", 32)
	if err == nil {
		var block cipher.Block
		if block, err = aes.NewCipher(key); err == nil {
			var aead cipher.AEAD
			if aead, err = cipher.NewGCMWithRandomNonce(block); err == nil {
				tokenCipher.Store(&aead)
			}
		}
	}
	if err != nil {
		panic(err) // the sizes are fixed, this cannot happen
	}
}

// seal encrypts a token for one column of one account; "" stays "".
func seal(userID, column, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	aead := tokenCipher.Load()
	if aead == nil {
		return "", errors.New("db: no token key set")
	}
	sealed := (*aead).Seal(nil, nil, []byte(token), []byte(userID+"/"+column))
	return sealedPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// open reads a stored token. A value that is not sealed, or that this key
// cannot read (SESSION_KEY changed), counts as no token: the account has to log
// in again.
func open(userID, column, stored string) (token string, ok bool) {
	if stored == "" {
		return "", true
	}
	rest, sealed := strings.CutPrefix(stored, sealedPrefix)
	aead := tokenCipher.Load()
	data, err := base64.RawStdEncoding.DecodeString(rest)
	if !sealed || aead == nil || err != nil {
		return "", false
	}
	plain, err := (*aead).Open(nil, nil, data, []byte(userID+"/"+column))
	if err != nil {
		return "", false
	}
	return string(plain), true
}

// OpenTokens reads the two stored token columns of an account. ok is false when
// one of them cannot be read with the current key.
func OpenTokens(userID, access, refresh string) (string, string, bool) {
	a, aok := open(userID, "access", access)
	r, rok := open(userID, "refresh", refresh)
	return a, r, aok && rok
}

func sealTokens(userID, access, refresh string) (string, string, error) {
	a, err := seal(userID, "access", access)
	if err != nil {
		return "", "", err
	}
	r, err := seal(userID, "refresh", refresh)
	return a, r, err
}

// UnreadableTokens counts the accounts whose stored tokens the current key
// cannot read. The values are left as they are, so that the previous key brings
// them back.
func UnreadableTokens(ctx context.Context, pool *pgxpool.Pool) (unreadable int, err error) {
	type row struct{ id, access, refresh string }
	var list []row
	rows, err := pool.Query(ctx, `SELECT id, coalesce(access_token, ''), coalesce(refresh_token, '') FROM users
		WHERE coalesce(access_token, '') <> '' OR coalesce(refresh_token, '') <> ''`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.access, &r.refresh); err != nil {
			return 0, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, r := range list {
		if _, _, ok := OpenTokens(r.id, r.access, r.refresh); !ok {
			unreadable++
		}
	}
	return unreadable, nil
}
