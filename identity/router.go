package identity

import (
	"net/http"

	"github.com/gosaz-dev/gosaz/identity/handlers"
	"github.com/gosaz-dev/gosaz/identity/middleware"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

// RegisterRoutes registers all user system routes
func (us *IdentitySystem) RegisterRoutes(router *gosazhttp.Router) {
	// Create handlers
	userHandler := handlers.NewUserHandler(us.UserService)
	authHandler := handlers.NewAuthHandler(us.AuthService, us.UserService, us.BackendRegistry)
	authMiddleware := middleware.NewAuthenticationMiddlewareWithPermissionService(
		us.BackendRegistry,
		us.SessionRepo,
		us.UserRepo,
		us.PermissionService,
	)

	// Auth routes (public)
	router.Route("/api/auth", func(sub *gosazhttp.Router) {
		sub.Post("/register", authHandler.Register)
		sub.Post("/login", authHandler.Login)
		// Wrap handler with middleware
		sub.Post("/logout", func(w http.ResponseWriter, r *http.Request) {
			authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Logout)).ServeHTTP(w, r)
		})
		sub.Get("/me", func(w http.ResponseWriter, r *http.Request) {
			authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Me)).ServeHTTP(w, r)
		})
	})

	// User routes (protected)
	router.Route("/api/users", func(sub *gosazhttp.Router) {
		// Apply authentication middleware to all user routes
		sub.Use(authMiddleware.RequireAuth)

		sub.Get("/", userHandler.List)
		sub.Post("/", func(w http.ResponseWriter, r *http.Request) {
			authMiddleware.RequireSuperuser(http.HandlerFunc(userHandler.Create)).ServeHTTP(w, r)
		})
		sub.Get("/{id}", userHandler.Retrieve)
		sub.Put("/{id}", userHandler.Update)
		sub.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			authMiddleware.RequireSuperuser(http.HandlerFunc(userHandler.Delete)).ServeHTTP(w, r)
		})
	})
}
