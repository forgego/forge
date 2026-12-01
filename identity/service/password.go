package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/forgego/forge/identity/config"
	"github.com/forgego/forge/identity/models"
	"github.com/forgego/forge/identity/repository"
	"github.com/forgego/forge/identity/utils"
)

var ErrResetNotifierNotConfigured = fmt.Errorf("password reset notifier is not configured")

// PasswordResetNotifier is responsible for delivering password reset tokens.
type PasswordResetNotifier interface {
	SendPasswordReset(ctx context.Context, user *models.User, token string) error
}

// passwordService implements PasswordService interface
type passwordService struct {
	userRepo       repository.UserRepository
	tokenRepo      repository.TokenRepository
	passwordPolicy config.PasswordPolicy
	notifier       PasswordResetNotifier
}

// NewPasswordService creates a new password service
func NewPasswordService(
	userRepo repository.UserRepository,
	tokenRepo repository.TokenRepository,
	policy config.PasswordPolicy,
) PasswordService {
	return &passwordService{
		userRepo:       userRepo,
		tokenRepo:      tokenRepo,
		passwordPolicy: policy,
	}
}

// NewPasswordServiceWithNotifier creates a password service with reset token delivery support.
func NewPasswordServiceWithNotifier(
	userRepo repository.UserRepository,
	tokenRepo repository.TokenRepository,
	policy config.PasswordPolicy,
	notifier PasswordResetNotifier,
) PasswordService {
	return &passwordService{
		userRepo:       userRepo,
		tokenRepo:      tokenRepo,
		passwordPolicy: policy,
		notifier:       notifier,
	}
}

// ChangePassword changes a user's password and revokes the user's other sessions.
func (s *passwordService) ChangePassword(ctx context.Context, userID int64, req *ChangePasswordRequest) error {
	// Get user
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return ErrUserNotFound
	}

	// Verify current password
	if !utils.CheckPassword(req.CurrentPassword, user.Password) {
		return fmt.Errorf("current password is incorrect")
	}

	// Validate new password
	if err := s.ValidatePassword(req.NewPassword, user); err != nil {
		return err
	}

	// Hash new password
	hashedPassword, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	mutations, ok := s.userRepo.(repository.UserMutations)
	var updateErr error
	if passwordMutations, supportsRevocation := s.userRepo.(repository.PasswordSessionMutations); supportsRevocation {
		updateErr = passwordMutations.ChangePasswordAndRevokeOtherSessions(ctx, userID, user.Password, hashedPassword, req.CurrentSessionKey, time.Now())
	} else if ok {
		updateErr = mutations.ChangePasswordIfCurrent(ctx, userID, user.Password, hashedPassword, time.Now())
	} else {
		now := time.Now()
		user.Password, user.PasswordChangedAt, user.MustChangePassword = hashedPassword, &now, false
		updateErr = s.userRepo.Update(ctx, user)
	}
	if err := updateErr; err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}

	return nil
}

// RequestPasswordReset requests a password reset
func (s *passwordService) RequestPasswordReset(ctx context.Context, email string) error {
	if s.notifier == nil {
		return ErrResetNotifierNotConfigured
	}
	// Get user by email
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		// Don't reveal if user exists or not (security best practice)
		return nil
	}

	// Generate reset token
	token, err := generateSecureToken()
	if err != nil {
		return fmt.Errorf("failed to generate token: %w", err)
	}

	// Hash token before storing
	hashedToken, err := utils.HashPassword(token)
	if err != nil {
		return fmt.Errorf("failed to hash token: %w", err)
	}

	// Create reset token
	resetToken := &models.PasswordResetToken{
		UserID:    user.ID,
		Token:     hashedToken,
		ExpiresAt: time.Now().Add(1 * time.Hour), // 1 hour expiry
	}

	if err := s.tokenRepo.CreatePasswordResetToken(ctx, resetToken); err != nil {
		return fmt.Errorf("failed to create reset token: %w", err)
	}

	if err := s.notifier.SendPasswordReset(ctx, user, token); err != nil {
		return fmt.Errorf("failed to send password reset token: %w", err)
	}

	return nil
}

// ResetPassword resets a password using a token
func (s *passwordService) ResetPassword(ctx context.Context, token string, newPassword string) error {
	// Get reset token
	resetToken, err := s.tokenRepo.GetPasswordResetToken(ctx, token)
	if err != nil {
		return fmt.Errorf("invalid or expired token")
	}

	// Check if token is used
	if resetToken.IsUsed() {
		return fmt.Errorf("token has already been used")
	}

	// Check if token is expired
	if resetToken.IsExpired() {
		return fmt.Errorf("token has expired")
	}

	// Get user
	user, err := s.userRepo.GetByID(ctx, resetToken.UserID)
	if err != nil {
		return ErrUserNotFound
	}

	// Validate new password
	if err := s.ValidatePassword(newPassword, user); err != nil {
		return err
	}

	// Hash new password
	hashedPassword, err := utils.HashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	mutations, ok := s.userRepo.(repository.UserMutations)
	var commitErr error
	if ok && sharedTokenTransaction(s.userRepo, s.tokenRepo) {
		commitErr = mutations.CommitPasswordReset(ctx, resetToken.ID, user.ID, hashedPassword, time.Now())
	} else if tokenCommit, supportsCommit := s.tokenRepo.(repository.TokenCommitRepository); ok && supportsCommit {
		commitErr = tokenCommit.CommitPasswordReset(ctx, mutations, resetToken.ID, user.ID, hashedPassword, time.Now())
	} else {
		commitErr = consumeThenWrite(func() error {
			return s.tokenRepo.DeletePasswordResetToken(ctx, resetToken.Token)
		}, func() error {
			now := time.Now()
			if ok {
				return mutations.ChangePasswordIfCurrent(ctx, user.ID, user.Password, hashedPassword, now)
			}
			user.Password, user.PasswordChangedAt, user.MustChangePassword = hashedPassword, &now, false
			return s.userRepo.Update(ctx, user)
		})
	}
	if err := commitErr; err != nil {
		return fmt.Errorf("failed to reset password: %w", err)
	}
	return nil
}

// ValidatePassword validates a password against policy
func (s *passwordService) ValidatePassword(password string, user *models.User) error {
	policy := s.passwordPolicy

	// Check minimum length
	if len(password) < policy.MinLength {
		return fmt.Errorf("password must be at least %d characters", policy.MinLength)
	}
	if len([]byte(password)) > utils.MaxPasswordBytes {
		return utils.ErrPasswordTooLong
	}

	// Check complexity requirements
	hasUpper := false
	hasLower := false
	hasNumber := false
	hasSymbol := false

	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSymbol = true
		}
	}

	if policy.RequireUppercase && !hasUpper {
		return fmt.Errorf("password must contain at least one uppercase letter")
	}

	if policy.RequireLowercase && !hasLower {
		return fmt.Errorf("password must contain at least one lowercase letter")
	}

	if policy.RequireNumbers && !hasNumber {
		return fmt.Errorf("password must contain at least one number")
	}

	if policy.RequireSymbols && !hasSymbol {
		return fmt.Errorf("password must contain at least one symbol")
	}

	// Check against common passwords (simplified)
	commonPasswords := []string{"password", "123456", "password123", "admin", "letmein"}
	passwordLower := strings.ToLower(password)
	for _, common := range commonPasswords {
		if passwordLower == common {
			return fmt.Errorf("password is too common")
		}
	}

	return nil
}

// CheckPassword checks if a password matches
func (s *passwordService) CheckPassword(user *models.User, password string) bool {
	return utils.CheckPassword(password, user.Password)
}

// generateSecureToken generates a secure random token
func generateSecureToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
