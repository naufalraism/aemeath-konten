// Package auth hashes and checks passwords.
//
// Aemeath has no password helper, so this uses PBKDF2-SHA256 from the Go
// standard library (crypto/pbkdf2, Go 1.24 and later) with 600,000
// iterations, the number OWASP recommends for it. A stored hash looks like
//
//	pbkdf2-sha256$600000$<salt, base64>$<hash, base64>
//
// so the number of iterations can be raised later without breaking old hashes.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

const (
	scheme     = "pbkdf2-sha256"
	iterations = 600_000
	saltBytes  = 16
	keyBytes   = 32
)

var b64 = base64.RawStdEncoding

// Hash returns a new hash of password with a random salt.
func Hash(password string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyBytes)
	if err != nil {
		return "", err
	}
	return scheme + "$" + strconv.Itoa(iterations) + "$" + b64.EncodeToString(salt) + "$" + b64.EncodeToString(key), nil
}

// ErrMalformed is returned by Check for a stored value that is not a hash
// written by Hash.
var ErrMalformed = errors.New("auth: malformed password hash")

// Check reports whether password matches hash, in constant time.
func Check(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != scheme {
		return false, ErrMalformed
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return false, ErrMalformed
	}
	salt, err := b64.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false, ErrMalformed
	}
	want, err := b64.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false, ErrMalformed
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummy is checked when a login names an email that has no account, so that
// the answer takes as long as for a wrong password and does not tell an
// attacker which emails exist.
var dummy, _ = Hash("aemeath-konten: no such user")

// CheckMissing spends the same time as Check on a password that cannot match.
func CheckMissing(password string) {
	_, _ = Check(dummy, password)
}
