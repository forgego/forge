# Identity Architecture (`identity/`)

## Database Tables & Migrations

`identity.SetupIdentitySystem` reads and writes nine tables:

- `users`, `user_sessions`
- `permissions`, `groups`, `user_permissions`, `user_groups`, `group_permissions`
- `email_verification_tokens`, `password_reset_tokens`

Embedded PostgreSQL and SQLite migrations are tracked in `gosaz_identity_migrations` (separate from `gosaz_migrations` and `gosaz_framework_migrations`):

- **CLI**: `saz migrate identity` (and `saz migrate status` reports identity version once `gosaz_identity_migrations` exists).
- **Go API**: `identity.Migrate(ctx, database)`, `identity.Version(ctx, database)`, `identity.LatestVersion(driver)`, and `identity.CheckMigrated(ctx, database)`.
- **`saz auth` projects**: Use their own generated `users` model and migrations instead; `saz migrate up` does not apply built-in identity migrations.

## Components Created by `identity.SetupIdentitySystem(database, cfg)`

- **Repositories (`identity/repository/`)**: `UserRepo`, `SessionRepo`, `TokenRepo`, `PermissionRepo`, `GroupRepo`
- **Services (`identity/service/`)**: `UserService`, `AuthService`, `PasswordService`, `PermissionService`
- **Backends (`identity/backends/`)**: `PasswordBackend`, `TokenBackend` registered on `BackendRegistry`
- **HTTP Handlers & Middleware (`identity/handlers/`, `identity/middleware/`)**: Login/logout, token auth, password reset (hashed-token flow + notifier), and `RequirePermission`

## Integration with Admin & API

- **Admin**: Add a custom authenticator via `adminSite.SetLoginAuthenticator(...)` (runs first, then falls back to `GOSAZ_ADMIN_USERNAME`/`GOSAZ_ADMIN_PASSWORD` on `rest.ErrInvalidLogin` if those env vars are set).
- **REST API**: Configure `ViewSetConfig.Authentication` (`api/authentication`) and `ViewSetConfig.Permissions` (`api/permissions`).
