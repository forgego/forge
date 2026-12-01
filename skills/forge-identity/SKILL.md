---
name: forge-identity
description: Implement authentication, password hashing, users, groups, permissions, sessions, and tokens in Forge using `github.com/forgego/forge/identity` and `forge auth`. Use when setting up user auth, password resets, `RequirePermission`, or `SetupIdentitySystem`. Do NOT use for REST API ViewSet serializer fields (use `forge-api`) or admin `ListDisplay` config (use `forge-admin`).
license: MIT
compatibility: Go 1.26.10+, PostgreSQL 15
metadata:
  author: forgego
  version: "0.2"
---

# Forge Identity & Authentication

`github.com/forgego/forge/identity` implements a repository + service + backend architecture for users, bcrypt password hashing, sessions, tokens, password resets, groups, and permissions.

## Golden Path

Scaffold auth into a project:

```bash
forge auth
```

Or wire `identity.SetupIdentitySystem` programmatically (after creating the
identity tables via `forge migrate identity` or `identity.Migrate`):

```go
if err := identity.Migrate(ctx, database); err != nil {
	return err
}
idSys, err := identity.SetupIdentitySystem(database, nil)
if err != nil {
	return err
}
```

Apply built-in identity tables from the CLI (tracked in `forge_identity_migrations`):

```bash
forge migrate identity
```

Password hashing & verification (`identity/password.go`):

```go
hashed, err := identity.HashPassword("s3cr3t-password")
ok := identity.CheckPassword("s3cr3t-password", hashed) // or identity.CheckPasswordHash("s3cr3t-password", hashed)
```

## Hard Guardrails

- **Identity tables are opt-in**: `identity.SetupIdentitySystem` requires 9 tables (`users`, `user_sessions`, `permissions`, `groups`, `user_permissions`, `user_groups`, `group_permissions`, `email_verification_tokens`, `password_reset_tokens`), tracked in `forge_identity_migrations`. Run `forge migrate identity` or `identity.Migrate(ctx, database)` to create them. `forge migrate up` intentionally skips them because `forge auth` projects use their own generated `users` model and table instead.

- **No OAuth/OIDC, social login, or field-level permissions**: Only password/token/session auth and user/group/model permissions are implemented (`docs-site/docs/status.md`).
- **No custom user model**: `identity/repository/user.go` uses `identity/models.User`.
- **Avoid double-hashing**: `identity` guards against re-hashing strings with `$2a$`, `$2b$`, or `$2y$` bcrypt prefixes, and `forge auth` + `forge generate --api` can duplicate user serializers if both are run in the same package — check generated `api_gen.go` if customizing `app/auth`.
- **`RequirePermission`**: Enforces `PermissionService.CheckPermission` with superuser (`IsSuperuser`) bypass and staff fallback.

## References

- [Identity repositories, services & backends](references/identity.md)
