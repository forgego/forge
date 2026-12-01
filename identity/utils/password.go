package utils

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	// DefaultCost is the default bcrypt cost
	DefaultCost = bcrypt.DefaultCost
	// MinCost is the minimum bcrypt cost
	MinCost = bcrypt.MinCost
	// MaxCost is the maximum bcrypt cost
	MaxCost = bcrypt.MaxCost
	// MaxPasswordBytes is the maximum password length accepted by bcrypt (72 bytes).
	MaxPasswordBytes = 72
)

// ErrPasswordTooLong is returned when a password exceeds MaxPasswordBytes (72 bytes).
var ErrPasswordTooLong = bcrypt.ErrPasswordTooLong

// IsHashed returns true if the given string has a bcrypt hash prefix ($2a$, $2b$, or $2y$).
// Use this only when inspecting stored values; never skip hashing user-supplied input with it.
func IsHashed(password string) bool {
	return strings.HasPrefix(password, "$2a$") ||
		strings.HasPrefix(password, "$2b$") ||
		strings.HasPrefix(password, "$2y$")
}

// HashPassword hashes a password using bcrypt
func HashPassword(password string) (string, error) {
	return HashPasswordWithCost(password, DefaultCost)
}

// HashPasswordWithCost hashes a password with a specific bcrypt cost.
// Passwords longer than MaxPasswordBytes (72 bytes) return ErrPasswordTooLong.
func HashPasswordWithCost(password string, cost int) (string, error) {
	if len([]byte(password)) > MaxPasswordBytes {
		return "", ErrPasswordTooLong
	}
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(bytes), nil
}

// CheckPassword checks if a password matches a hash
func CheckPassword(password, hash string) bool {
	if len(password) > MaxPasswordBytes {
		return false
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// CheckPasswordHash is an alias for CheckPassword (Django-style naming)
func CheckPasswordHash(password, hash string) bool {
	return CheckPassword(password, hash)
}

// NeedsRehash checks if a password hash needs to be rehashed (e.g., cost changed)
func NeedsRehash(hash string, cost int) bool {
	actualCost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return true // If we can't determine cost, assume it needs rehashing
	}
	return actualCost != cost
}
