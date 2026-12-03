package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity/config"
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/identity/repository"
	"github.com/gosaz-dev/gosaz/identity/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testPasswordResetNotifier struct {
	lastUserID int64
	lastToken  string
	err        error
	calls      int
}

func (n *testPasswordResetNotifier) SendPasswordReset(ctx context.Context, user *models.User, token string) error {
	n.calls++
	n.lastUserID = user.ID
	n.lastToken = token
	return n.err
}

func setupPasswordServiceTest(t *testing.T) (PasswordService, *db.DB, context.Context) {
	testDB := setupTestDB(t)
	userRepo := repository.NewUserRepository(testDB)
	tokenRepo := repository.NewTokenRepository(testDB)

	// Use default password policy
	policy := config.DefaultIdentityConfig().PasswordPolicy
	service := NewPasswordServiceWithNotifier(userRepo, tokenRepo, policy, &testPasswordResetNotifier{})
	ctx := context.Background()
	return service, testDB, ctx
}

func TestPasswordService_ChangePassword(t *testing.T) {
	service, testDB, ctx := setupPasswordServiceTest(t)
	defer testDB.Close()

	// Create test user
	userRepo := repository.NewUserRepository(testDB)
	hashedPassword, _ := utils.HashPassword("oldpassword")
	user := &models.User{
		Username: "testuser",
		Email:    "test@example.com",
		Password: hashedPassword,
		IsActive: true,
	}
	err := userRepo.Create(ctx, user)
	require.NoError(t, err)

	t.Run("changes password successfully", func(t *testing.T) {
		req := &ChangePasswordRequest{
			CurrentPassword: "oldpassword",
			NewPassword:     "NewPassword123!",
		}

		err := service.ChangePassword(ctx, user.ID, req)
		require.NoError(t, err)

		// Verify password was changed
		updated, err := userRepo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		assert.True(t, utils.CheckPassword("NewPassword123!", updated.Password))
		assert.False(t, utils.CheckPassword("oldpassword", updated.Password))
	})

	t.Run("fails with incorrect current password", func(t *testing.T) {
		req := &ChangePasswordRequest{
			CurrentPassword: "wrongpassword",
			NewPassword:     "NewPassword123!",
		}

		err := service.ChangePassword(ctx, user.ID, req)
		assert.Error(t, err)
	})

	t.Run("fails with weak new password", func(t *testing.T) {
		req := &ChangePasswordRequest{
			CurrentPassword: "oldpassword",
			NewPassword:     "123", // Too short
		}

		err := service.ChangePassword(ctx, user.ID, req)
		assert.Error(t, err)
	})
}

func TestPasswordService_ChangePasswordKeepsCurrentSession(t *testing.T) {
	service, testDB, ctx := setupPasswordServiceTest(t)
	defer testDB.Close()
	users := repository.NewUserRepository(testDB)
	sessions := repository.NewSessionRepository(testDB)
	hash, err := utils.HashPassword("oldpassword")
	require.NoError(t, err)
	user := &models.User{Username: "session-user", Email: "session-user@example.com", Password: hash, IsActive: true}
	require.NoError(t, users.Create(ctx, user))
	for _, key := range []string{"current-session", "other-session"} {
		require.NoError(t, sessions.Create(ctx, &models.UserSession{UserID: user.ID, SessionKey: key}))
	}

	require.NoError(t, service.ChangePassword(ctx, user.ID, &ChangePasswordRequest{
		CurrentPassword:   "oldpassword",
		NewPassword:       "NewPassword123!",
		CurrentSessionKey: "current-session",
	}))
	_, err = sessions.GetByKey(ctx, "current-session")
	require.NoError(t, err)
	_, err = sessions.GetByKey(ctx, "other-session")
	require.Error(t, err)
}

func TestValidatePasswordTooLongBeforeMinLength(t *testing.T) {
	service := NewPasswordService(nil, nil, config.PasswordPolicy{MinLength: 80})
	err := service.ValidatePassword(strings.Repeat("x", 73), nil)
	require.ErrorIs(t, err, utils.ErrPasswordTooLong)
}

func TestPasswordService_ValidatePassword(t *testing.T) {
	service, testDB, _ := setupPasswordServiceTest(t)
	defer testDB.Close()

	user := &models.User{
		ID:       1,
		Username: "testuser",
		Email:    "test@example.com",
	}

	t.Run("validates strong password", func(t *testing.T) {
		err := service.ValidatePassword("StrongPassword123!", user)
		assert.NoError(t, err)
	})

	t.Run("rejects short password", func(t *testing.T) {
		err := service.ValidatePassword("short", user)
		assert.Error(t, err)
	})

	t.Run("rejects password matching username", func(t *testing.T) {
		err := service.ValidatePassword("testuser", user)
		assert.Error(t, err)
	})

	t.Run("rejects password matching email", func(t *testing.T) {
		err := service.ValidatePassword("test@example.com", user)
		assert.Error(t, err)
	})

	t.Run("rejects password exceeding 72 bytes", func(t *testing.T) {
		err := service.ValidatePassword("Ab1!"+strings.Repeat("x", 69), user)
		assert.Error(t, err)
		assert.True(t, errors.Is(err, utils.ErrPasswordTooLong))
	})
}

func TestPasswordService_CheckPassword(t *testing.T) {
	service, testDB, ctx := setupPasswordServiceTest(t)
	defer testDB.Close()

	// Create test user
	userRepo := repository.NewUserRepository(testDB)
	hashedPassword, _ := utils.HashPassword("correctpassword")
	user := &models.User{
		Username: "testuser",
		Email:    "test@example.com",
		Password: hashedPassword,
		IsActive: true,
	}
	err := userRepo.Create(ctx, user)
	require.NoError(t, err)

	t.Run("returns true for correct password", func(t *testing.T) {
		assert.True(t, service.CheckPassword(user, "correctpassword"))
	})

	t.Run("returns false for incorrect password", func(t *testing.T) {
		assert.False(t, service.CheckPassword(user, "wrongpassword"))
	})
}

func TestPasswordService_RequestPasswordReset(t *testing.T) {
	service, testDB, ctx := setupPasswordServiceTest(t)
	defer testDB.Close()

	// Create test user
	userRepo := repository.NewUserRepository(testDB)
	tokenRepo := repository.NewTokenRepository(testDB)
	hashedPassword, _ := utils.HashPassword("password123")
	user := &models.User{
		Username: "testuser",
		Email:    "test@example.com",
		Password: hashedPassword,
		IsActive: true,
	}
	err := userRepo.Create(ctx, user)
	require.NoError(t, err)

	t.Run("creates password reset token", func(t *testing.T) {
		err := service.RequestPasswordReset(ctx, "test@example.com")
		require.NoError(t, err)

		var total int
		err = testDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM password_reset_tokens").Scan(&total)
		require.NoError(t, err)
		assert.Equal(t, 1, total)
	})

	t.Run("handles non-existent email gracefully", func(t *testing.T) {
		// Should not return error to prevent email enumeration
		err := service.RequestPasswordReset(ctx, "nonexistent@example.com")
		assert.NoError(t, err)
	})

	t.Run("sends token via notifier when configured", func(t *testing.T) {
		notifier := &testPasswordResetNotifier{}
		policy := config.DefaultIdentityConfig().PasswordPolicy
		notifierService := NewPasswordServiceWithNotifier(userRepo, tokenRepo, policy, notifier)

		err := notifierService.RequestPasswordReset(ctx, "test@example.com")
		require.NoError(t, err)
		assert.Equal(t, 1, notifier.calls)
		assert.Equal(t, user.ID, notifier.lastUserID)
		assert.NotEmpty(t, notifier.lastToken)
	})

	t.Run("returns error when notifier fails", func(t *testing.T) {
		notifier := &testPasswordResetNotifier{err: errors.New("smtp unavailable")}
		policy := config.DefaultIdentityConfig().PasswordPolicy
		notifierService := NewPasswordServiceWithNotifier(userRepo, tokenRepo, policy, notifier)

		err := notifierService.RequestPasswordReset(ctx, "test@example.com")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to send password reset token")
	})
}

func TestPasswordService_ResetPassword(t *testing.T) {
	service, testDB, ctx := setupPasswordServiceTest(t)
	defer testDB.Close()

	// Create test user
	userRepo := repository.NewUserRepository(testDB)
	tokenRepo := repository.NewTokenRepository(testDB)
	hashedPassword, _ := utils.HashPassword("oldpassword")
	user := &models.User{
		Username: "testuser",
		Email:    "test@example.com",
		Password: hashedPassword,
		IsActive: true,
	}
	err := userRepo.Create(ctx, user)
	require.NoError(t, err)

	t.Run("resets password with valid token", func(t *testing.T) {
		// Create reset token - need to generate token string first
		// This is a simplified test - in real implementation, token generation would be handled
		token := &models.PasswordResetToken{
			UserID:    user.ID,
			Token:     "test-reset-token-12345",
			ExpiresAt: time.Now().Add(1 * time.Hour),
		}
		err := tokenRepo.CreatePasswordResetToken(ctx, token)
		require.NoError(t, err)

		// Reset password
		err = service.ResetPassword(ctx, token.Token, "NewPassword123!")
		require.NoError(t, err)

		// Verify password was changed
		updated, err := userRepo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		assert.True(t, utils.CheckPassword("NewPassword123!", updated.Password))
	})

	t.Run("fails with invalid token", func(t *testing.T) {
		err := service.ResetPassword(ctx, "invalid-token", "NewPassword123!")
		assert.Error(t, err)
	})

	t.Run("fails with expired token", func(t *testing.T) {
		rawToken := "expired-reset-token"
		hashedToken, hashErr := utils.HashPassword(rawToken)
		require.NoError(t, hashErr)

		token := &models.PasswordResetToken{
			UserID:    user.ID,
			Token:     hashedToken,
			ExpiresAt: time.Now().Add(-1 * time.Hour),
		}
		err := tokenRepo.CreatePasswordResetToken(ctx, token)
		require.NoError(t, err)

		err = service.ResetPassword(ctx, rawToken, "NewPassword123!")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expired")
	})

	t.Run("resets password when token is stored hashed", func(t *testing.T) {
		rawToken := "raw-reset-token-for-hash-path"
		hashedToken, hashErr := utils.HashPassword(rawToken)
		require.NoError(t, hashErr)

		token := &models.PasswordResetToken{
			UserID:    user.ID,
			Token:     hashedToken,
			ExpiresAt: time.Now().Add(1 * time.Hour),
		}
		err := tokenRepo.CreatePasswordResetToken(ctx, token)
		require.NoError(t, err)

		err = service.ResetPassword(ctx, rawToken, "AnotherNewPassword123!")
		require.NoError(t, err)

		updated, err := userRepo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		assert.True(t, utils.CheckPassword("AnotherNewPassword123!", updated.Password))

		var remaining int
		err = testDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM password_reset_tokens WHERE id = $1", token.ID).Scan(&remaining)
		require.NoError(t, err)
		assert.Equal(t, 0, remaining)
	})
}
