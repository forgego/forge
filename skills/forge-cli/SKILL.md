---
name: forge-cli
description: Use the Forge CLI (`forge`) for project scaffolding, app/model/api generation, AST codegen, SQL migrations, dev server, checks, and superuser creation. Trigger on `forge new`, `forge add`, `forge auth`, `forge generate`, `forge makemigrations`, `forge migrate`, `forge runserver`, `forge createsuperuser`, `forge check`, `forge test`, or `forge version`. Do NOT use for modifying the Forge framework repository itself (use `forge-contributor`).
license: MIT
compatibility: Go 1.26.10+, github.com/forgego/forge v0.2.x
metadata:
  author: forgego
  version: "0.2"
---

# Forge CLI

`forge` is the command-line workflow for scaffolding projects, generating type-safe model/API code, managing SQL migrations, and running the server.

## Command Surface

| Command | Purpose | Key Flags |
|---|---|---|
| `forge version` | Print CLI version | — |
| `forge new <name>` | Scaffold a new project | `--database` (`postgres`/`sqlite`), `--template` (`simple`/`advanced`), `--docker=false` |
| `forge add app <name>` | Create `app/<name>/` (`models.go`, `admin.go`, `api.go`) | `--example` |
| `forge add model <name>` | Add a model to an app | `--app <name>` |
| `forge add api <name>` | Add an API file to an app | `--app <name>` |
| `forge add handler <name>` | Add an HTTP handler | `--app <name>` |
| `forge add service <name>` | Add a service | `--app <name>` |
| `forge auth` | Scaffold `app/auth` and wire auth routes in root `main.go` (silently skipped if root `main.go` is absent) | — |
| `forge generate` | AST-parse models and emit `gen.go` (and `api_gen.go` with `--api`) | `--models`, `--output`, `--api`, `--strict` |
| `forge makemigrations <name>` | Diff models vs migration history and write a single `<version>_<name>.sql` file | `--auto`, `--models`, `--path`, `--with-down`, `--empty` |
| `forge migrate up` | Apply framework, enabled identity, audit, then app migrations | `--path`, `--schema`, `--dry-run`, `--allow-destructive`, `--allow-out-of-order`, `--direct-dsn`, `--lock-wait`, `--ddl-lock-timeout`, `--statement-timeout` |
| `forge migrate to <version>` | Apply migrations through a target version | Same flags as `migrate up` |
| `forge migrate rollback` | Roll back application migrations | `--path`, `--steps`, `--to` |
| `forge migrate status` | Show migration files and framework, identity, and app state | `--path` |
| `forge migrate show` | Preview planned migration SQL from current models | `--sql`, `--verbose` |
| `forge migrate lint` | Lint migration files | `--verbose` |
| `forge migrate fake` / `force` / `baseline` | Legacy commands unavailable with the native migration ledger | — |
| `forge migrate recover` | Inspect or resolve incomplete app migrations; verify up checksums | `--version`, `--mark-applied`, `--delete-failed`, `--verify` |
| `forge createsuperuser` | Create an admin/superuser account | — |
| `forge runserver` | Run `cmd/server/main.go` | — |
| `forge check` | Run Go static analysis (`go vet`, optional linters) | `--vet`, `--staticcheck`, `--golangci-lint`, `--all`, `--path` |
| `forge test` | Run project Go tests | — |

## Golden-Path Workflow

```bash
forge new myapp --database postgres --template simple --docker=false
cd myapp
forge add app blog --example
forge generate --models ./app/blog --output ./app/blog
forge makemigrations initial --auto --models ./app/blog
forge migrate up
go run ./cmd/server
```

## Hard Guardrails

- **Version command**: Use `forge version` (there is no `--version` flag).
- **`makemigrations` requires `<name>`**: Always pass a migration name (e.g., `forge makemigrations initial --auto`).
- **`migrate up` requires `up`**: Always run `forge migrate up` (not bare `forge migrate`). Application rollback is `forge migrate rollback`; `forge migrate squash` is not implemented.
- **Native migration files and ledger**: use one `000001_name.sql` file with optional `-- forge:down`. `-- forge:txmode none` disables the per-file transaction for PostgreSQL. Pre-v1 `schema_migrations` and `forge_migration_checksums` ledgers are incompatible: back up required data, recreate the database/schema, and reapply migrations.
- **Pass `--models` and `--output` together**: `forge generate` defaults `--models` to `./app` if it exists (else `./models`) and `--output` to `./models`. When targeting an app directory, pass both: `forge generate --models ./app/blog --output ./app/blog`.
- **`--api` PK rule**: `forge generate --api` rejects any model whose primary key is not a single auto-increment `int64` named `id`.
- **`forge shell`**: Currently a minimal 5-command loop (`help`, `history`, `clear`, `models`, `dbinfo` where `models`/`dbinfo` print `"pending"`); do not rely on it as a Go REPL.

## References

- [Installation & project layout](references/installation.md)
- [Quickstart walkthrough](references/quickstart.md)
- [AST code generation details](references/code-generation.md)
