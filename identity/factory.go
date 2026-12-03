package identity

import (
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity/backends"
	"github.com/gosaz-dev/gosaz/identity/config"
	"github.com/gosaz-dev/gosaz/identity/repository"
	"github.com/gosaz-dev/gosaz/identity/service"
)

// IdentitySystem holds all identity system components
type IdentitySystem struct {
	// Repositories
	UserRepo       repository.UserRepository
	SessionRepo    repository.SessionRepository
	TokenRepo      repository.TokenRepository
	PermissionRepo repository.PermissionRepository
	GroupRepo      repository.GroupRepository

	// Services
	UserService       service.UserService
	AuthService       service.AuthService
	PasswordService   service.PasswordService
	PermissionService service.PermissionService

	// Backends
	BackendRegistry backends.BackendRegistry

	// Config
	Config *config.IdentityConfig
}

// SetupIdentitySystem creates and configures the entire identity system
func SetupIdentitySystem(database *db.DB, userConfig *config.IdentityConfig) (*IdentitySystem, error) {
	// Use default config if not provided
	if userConfig == nil {
		userConfig = config.DefaultIdentityConfig()
	}

	// Create repositories
	userRepo := repository.NewUserRepository(database)
	sessionRepo := repository.NewSessionRepository(database)
	tokenRepo := repository.NewTokenRepository(database)
	permissionRepo := repository.NewPermissionRepository(database)
	groupRepo := repository.NewGroupRepository(database)

	// Create and register backends
	backendRegistry := backends.NewBackendRegistry()
	passwordBackend := backends.NewPasswordBackend(userRepo)
	tokenBackend := backends.NewTokenBackend(userRepo, sessionRepo)
	backendRegistry.Register(passwordBackend)
	backendRegistry.Register(tokenBackend)

	// Create services
	emailSender := &service.LogEmailSender{}
	userService := service.NewUserService(userRepo, tokenRepo, emailSender)
	authService := service.NewAuthServiceWithConfig(userRepo, sessionRepo, backendRegistry, userConfig)
	passwordService := service.NewPasswordService(userRepo, tokenRepo, userConfig.PasswordPolicy)
	permissionService := service.NewPermissionService(permissionRepo, userRepo)

	return &IdentitySystem{
		UserRepo:          userRepo,
		SessionRepo:       sessionRepo,
		TokenRepo:         tokenRepo,
		PermissionRepo:    permissionRepo,
		GroupRepo:         groupRepo,
		UserService:       userService,
		AuthService:       authService,
		PasswordService:   passwordService,
		PermissionService: permissionService,
		BackendRegistry:   backendRegistry,
		Config:            userConfig,
	}, nil
}
