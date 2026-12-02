---
title: CLI Reference
description: Complete command and flag reference for the forge CLI.
image: /social-card.png
---

# CLI Reference

Install the `forge` CLI:

```bash
go install github.com/forgego/forge/cmd/forge@latest
forge version
```

## Project & Scaffolding

| Command | Description | Key Flags |
|---|---|---|
| `forge new <name>` | Scaffold a new Forge project | `--database` (`postgres`/`sqlite`), `--template` (`simple`/`advanced`), `--docker` |
| `forge add app <name>` | Add `app/<name>/` (`models.go`, `admin.go`, `api.go`) | `--example` |
| `forge add model <name>` | Add a model to an app | `--app <name>` |
| `forge add api <name>` | Add an API ViewSet/serializer file | `--app <name>` |
| `forge add handler <name>` | Add an HTTP handler | `--app <name>` |
| `forge add service <name>` | Add a service interface and implementation | `--app <name>`, `--inject` |
| `forge auth` | Scaffold `app/auth` and wire auth routes in `main.go` at project root (silently skipped if root `main.go` does not exist) | — |

## Code Generation

```bash
forge generate --models ./app/blog --output ./app/blog
forge generate --models ./app/blog --output ./app/blog --api --strict
```

| Flag | Default | Description |
|---|---|---|
| `--models` | `./app` (if exists) else `./models` | Directory containing model `.go` files |
| `--output` | `./models` | Output directory for `gen.go` and `api_gen.go` |
| `--api` | `false` | Generate REST serializers, ViewSets, and route registration (`api_gen.go`) |
| `--strict` | `false` | Fail on any schema expression the AST parser cannot evaluate |

See [Code Generation](/docs/codegen/) for full details and caveats.

## Migrations

| Command | Description |
|---|---|
| `forge makemigrations <name> --auto --models <dir>` | Diff models vs migration SQL history and write a single `000001_name.sql` file (use `--with-down` for `-- forge:down`; use `--go` for a Go data migration) |
| `forge migrate up` | Apply all pending migrations and framework store tables |
| `forge migrate to <version>` | Apply application migrations through a target version |
| `forge migrate identity` | Apply embedded migrations for the built-in identity tables (`forge_identity_migrations`) |
| `forge migrate rollback` | Roll back the last applied migration |
| `forge migrate status` | Show applied, pending, and `DIRTY` versions |
| `forge migrate show [--sql] [--verbose]` | Preview planned migration changes from current models |
| `forge migrate lint [--verbose]` | Lint migration files and report state-loader warnings |
| `forge migrate fake [version]` | Legacy command; returns unavailable error with `forge_migrations` |
| `forge migrate force <version>` | Legacy command; returns unavailable error with `forge_migrations` |
| `forge migrate recover [--verify \| --version <n> --mark-applied \| --version <n> --delete-failed]` | Inspect/resolve incomplete state and verify SHA-256 up checksums |
| `forge migrate baseline` | Verify recorded migration up checksums (`--adopt` is unavailable) |
| `forge migrate squash` | Registered command; returns `NotImplemented` |

> **Multi-package projects:** Pass the package directory containing your models (e.g., `--models ./app/blog`), or `--models ./app` only when models live directly in that package. Passing a single subpackage when other apps already have migrations causes `makemigrations` to emit `DROP TABLE` for sibling tables.

## Server, Admin & Development

| Command | Description |
|---|---|
| `forge runserver` | Run `cmd/server/main.go` |
| `forge createsuperuser` | Create an admin/superuser account |
| `forge check` | Run `go vet` and optional Go linters (`--staticcheck`, `--golangci-lint`) |
| `forge test` | Run project Go tests |
| `forge shell` | Interactive shell with `help`, `history`, `clear`, `models` (lists project models from AST), `dbinfo` (shows database config) |
| `forge version` | Print CLI version |
