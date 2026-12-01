package utils

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword_And_IsHashed(t *testing.T) {
	plain := "my-secret-password"

	assert.False(t, IsHashed(plain))

	hash, err := HashPassword(plain)
	require.NoError(t, err)
	assert.NotEmpty(t, hash)
	assert.True(t, IsHashed(hash))
	cost, err := bcrypt.Cost([]byte(hash))
	require.NoError(t, err)
	assert.Equal(t, DefaultCost, cost)

	// CheckPassword works with original plain
	assert.True(t, CheckPassword(plain, hash))
	assert.False(t, CheckPassword("wrong-password", hash))
}

func TestHashPassword_AlwaysHashesBcryptShapedUserInput(t *testing.T) {
	// A user submitting a password shaped like a bcrypt hash must have it hashed,
	// not stored verbatim.
	bcryptShaped := "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	assert.True(t, IsHashed(bcryptShaped))

	hashed, err := HashPassword(bcryptShaped)
	require.NoError(t, err)
	assert.NotEqual(t, bcryptShaped, hashed)
	assert.True(t, CheckPassword(bcryptShaped, hashed))
}

func TestHashPassword_MaxLength72Bytes(t *testing.T) {
	exact72 := strings.Repeat("a", 72)
	hash, err := HashPassword(exact72)
	require.NoError(t, err)
	assert.True(t, CheckPassword(exact72, hash))

	tooLongASCII := strings.Repeat("a", 73)
	_, err = HashPassword(tooLongASCII)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPasswordTooLong))

	// 18 * 4-byte runes = 72 bytes (valid) vs 18 * 4 + 1 = 73 bytes (rejected)
	utf8Exact72 := strings.Repeat("🔑", 18)
	require.Equal(t, 72, len([]byte(utf8Exact72)))
	hashUTF8, err := HashPassword(utf8Exact72)
	require.NoError(t, err)
	assert.True(t, CheckPassword(utf8Exact72, hashUTF8))

	utf8TooLong := utf8Exact72 + "x"
	require.Equal(t, 73, len([]byte(utf8TooLong)))
	_, err = HashPassword(utf8TooLong)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPasswordTooLong))

	// Login check must also reject >72-byte inputs instead of silently truncating to 72 bytes.
	assert.False(t, CheckPassword(exact72+"extra", hash))
	assert.False(t, CheckPassword(utf8TooLong, hashUTF8))
}

func TestHashPasswordWithCost(t *testing.T) {
	hash, err := HashPasswordWithCost("custom-cost-pw", 12)
	require.NoError(t, err)
	cost, err := bcrypt.Cost([]byte(hash))
	require.NoError(t, err)
	assert.Equal(t, 12, cost)
}
