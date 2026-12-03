---
name: forge-migrations-schema
description: Generate, apply, inspect, roll back, and recover Forge SQL migrations with `forge makemigrations` and `forge migrate`. Use for schema evolution, migration ledger problems, transaction mode, migration ordering, or `db/migrate/runner`. Do NOT use for writing model structs/fields (use `forge-models`) or ORM queries (use `forge-orm`).
license: MIT
compatibility: Go 1.26.11+, PostgreSQL 15 (SQLite migration apply is experimental)
metadata:
  author: forgego
  version: "0.2"
---

# Forge Migrations & Schema

Forge diffs model ASTs against schema reconstructed from migration SQL. Each migration is one `<version>_<name>.sql` file, such as `000001_initial.sql`; `-- forge:down` separates optional rollback SQL. `-- forge:txmode none` opts out of the default per-file transaction for PostgreSQL migrations that require it. SQLite apply is experimental and does not support this transaction mode.

## Workflow

```bash
forge makemigrations initial --auto --models ./app/blog --with-down
forge migrate up --dry-run
forge migrate up
forge migrate status
forge migrate rollback
```

Review generated SQL before applying. `migrate up` runs framework migrations, identity migrations when `identity.enabled` is true, then application migrations. Each stream has its own ledger. `--allow-destructive` accepts detected destructive operations; `--allow-out-of-order` accepts pending versions below an applied version. `--direct-dsn` selects a direct PostgreSQL connection for all three streams, useful when the configured DSN points to a pooler or replica. PostgreSQL writes check recovery/read-only state and use an advisory lock.

## Command Reference

| Command | Purpose |
|---|---|
| `forge makemigrations <name> --auto` | Generate a numbered single-file migration from model changes |
| `forge makemigrations <name> --empty` | Create an empty SQL migration; add `--with-down` to scaffold rollback SQL |
| `forge makemigrations <name> --go` | Create a data-only Go migration skeleton (`NewGoMigration`) and `registry.go` |
| `forge migrate up` | Apply framework, enabled identity, and app migrations in order |
| `forge migrate up --dry-run` | Preview app migration SQL and stream order |
| `forge migrate status` | Show files and framework, identity, and app migration state |
| `forge migrate rollback [--steps N]` | Roll back app migrations in reverse application order |
| `forge migrate rollback --to VERSION` | Roll back app versions above the target |
| `forge migrate recover` | Inspect incomplete app migrations |
| `forge migrate recover --verify` | Verify applied app migrations against up checksums |
| `forge migrate recover --version N --mark-applied` | Resolve an incomplete migration after verifying its up changes are present |
| `forge migrate recover --version N --delete-failed` | Remove an incomplete entry after verifying its up changes are absent |

## Guardrails

- PostgreSQL 15 is Supported; SQLite migration apply is Experimental (see [the support contract](../../docs-site/docs/status.md)).
- A failure in a `txmode none` migration can leave partial changes. Inspect the database before choosing a recovery action.
- Legacy `schema_migrations` and `forge_migration_checksums` ledgers are incompatible with the native engine. Before using it on a pre-v1 database, back up required data, recreate the database/schema, and reapply the single-file migrations; the engine does not adopt old rows.
- Do not edit an applied migration. The ledger records a SHA-256 up checksum and blocks changed or missing applied files.
- `forge migrate fake`, `force`, and `baseline` are unavailable with the native ledger. `forge migrate squash` is not implemented.

## References

- [Detailed migration and recovery guide](references/migrations.md)
