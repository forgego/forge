---
title: Upgrading Forge
description: How to upgrade between Forge releases, regenerate code, and evolve migrations safely.
image: /social-card.png
---

# Upgrading Forge

Forge is currently pre-1.0 (`v0.3.x`). Follow this checklist whenever you upgrade the framework or CLI.

## Upgrade Steps

### 1. Update the CLI and Library Together

Keep the `forge` CLI at the same version as `github.com/gosaz-dev/gosaz` in `go.mod`:

```bash
go get github.com/gosaz-dev/gosaz@latest
go mod tidy
go install github.com/gosaz-dev/gosaz/cmd/forge@$(go list -m -f '{{.Version}}' github.com/gosaz-dev/gosaz)
forge version
```

### 2. Regenerate Model & API Code

Hand edits to `gen.go` and `api_gen.go` are not preserved. Re-run `forge generate` for every app package:

```bash
forge generate --models ./app/blog --output ./app/blog
# Or with REST API generation:
forge generate --models ./app/blog --output ./app/blog --api
```

### 3. Check Migrations & Bookkeeping

Applied migrations are never rewritten by Forge. After upgrading:

```bash
forge migrate status
forge migrate lint --verbose
forge migrate recover --verify
```

`forge migrate up` automatically applies any new framework store migrations (`forge_framework_migrations`) before your application migrations.

## Version-Specific Notes

### Upgrading from `v0.2.x` to `v0.3.0`

- **Go toolchain:** Forge `v0.3.0` requires Go `1.26.11+` (`1.26.11` and `1.27.4` are tested in CI).
- **Migrations:** the migration engine is new. Convert each `.up.sql`/`.down.sql` pair into one `.sql` file with a `-- forge:down` section, back up your data, recreate the database, and run `forge migrate up`. The engine stops if it finds the old `schema_migrations` ledger.
- **Identity:** apply the identity tables with `forge migrate identity` or `identity.Migrate`.
- **CSRF:** remove `security.csrf_secret_key` and the CSRF token helpers. Forge now checks the request origin; list other browser origins in `security.csrf_trusted_origins`.
- **API formats:** the XML and YAML renderers and the XML parser are removed.
- **Passwords:** passwords over 72 bytes are rejected.

See the [v0.3.0 changelog entry](/docs/changelog/#v030-2026-12-03) for every step.

### Upgrading from `v0.1.x` to `v0.2.0`

- **Go toolchain:** Forge `v0.2.0` requires Go `1.26.10+`.
- **Framework stores:** `server.stores` is removed; framework state always lives in the database. Pass `server.WithDatabase(database)` to `server.NewServer` and run `forge migrate up`.
- **Production defaults:** `app.debug` now defaults to `false`, `/info` is off unless `server.info_endpoint: true`, and `server.trusted_proxies` must list your reverse proxy.
- **Codegen & models:** Run `forge generate --models ./app/<app> --output ./app/<app>` (plus `--api` if used) so models embed `<Model>Generated` and generated viewsets pick up `RejectUnknownRequestFields`.
- **Migrations:** `makemigrations` now emits indexes for `DBIndex()`, unique indexes for `Meta.UniqueTogether`, and join tables for `ManyToManyField` (skipping synthesis when an explicit `Through` model exists).

See the [Changelog](/docs/changelog/) for the full `v0.1.1 -> v0.2.0` checklist and breaking-change details.
