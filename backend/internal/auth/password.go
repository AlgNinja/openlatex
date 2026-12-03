package auth

import (
	"errors"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrPasswordTooShort = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong  = errors.New("password must not exceed 72 bytes")
)

// HashPassword generates a salted bcrypt hash using at least cost 12.
// bcrypt automatically generates a cryptographically random 128-bit salt per password.
func HashPassword(password string, cost int) (string, error) {
	if len(password) < 8 {
		return "", ErrPasswordTooShort
	}
	if len([]byte(password)) > 72 {
		return "", ErrPasswordTooLong
	}
	if cost < 12 {
		cost = 12
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword compares a plaintext password against a stored salted bcrypt hash.
func VerifyPassword(hash, password string) bool {
	if hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
