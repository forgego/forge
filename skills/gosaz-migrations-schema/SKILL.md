---
name: gosaz-migrations-schema
description: Generate, apply, inspect, roll back, and recover Gosaz SQL migrations with `saz makemigrations` and `saz migrate`. Use for schema evolution, migration ledger problems, transaction mode, migration ordering, or `db/migrate/runner`. Do NOT use for writing model structs/fields (use `gosaz-models`) or ORM queries (use `gosaz-orm`).
license: MIT
compatibility: Go 1.26.11+, PostgreSQL 15 (SQLite migration apply is experimental)
metadata:
  author: gosaz-dev
  version: "0.2"
---

# Gosaz Migrations & Schema

Gosaz diffs model ASTs against schema reconstructed from migration SQL. Each migration is one `<version>_<name>.sql` file, such as `000001_initial.sql`; `-- gosaz:down` separates optional rollback SQL. `-- gosaz:txmode none` opts out of the default per-file transaction for PostgreSQL migrations that require it. SQLite apply is experimental and does not support this transaction mode.

## Workflow

```bash
saz makemigrations initial --auto --models ./app/blog --with-down
saz migrate up --dry-run
saz migrate up
saz migrate status
saz migrate rollback
```

Review generated SQL before applying. `migrate up` runs framework migrations, identity migrations when `identity.enabled` is true, then application migrations. Each stream has its own ledger. `--allow-destructive` accepts detected destructive operations; `--allow-out-of-order` accepts pending versions below an applied version. `--direct-dsn` selects a direct PostgreSQL connection for all three streams, useful when the configured DSN points to a pooler or replica. PostgreSQL writes check recovery/read-only state and use an advisory lock.

## Command Reference

| Command | Purpose |
|---|---|
| `saz makemigrations <name> --auto` | Generate a numbered single-file migration from model changes |
| `saz makemigrations <name> --empty` | Create an empty SQL migration; add `--with-down` to scaffold rollback SQL |
| `saz makemigrations <name> --go` | Create a data-only Go migration skeleton (`NewGoMigration`) and `registry.go` |
| `saz migrate up` | Apply framework, enabled identity, and app migrations in order |
| `saz migrate up --dry-run` | Preview app migration SQL and stream order |
| `saz migrate status` | Show files and framework, identity, and app migration state |
| `saz migrate rollback [--steps N]` | Roll back app migrations in reverse application order |
| `saz migrate rollback --to VERSION` | Roll back app versions above the target |
| `saz migrate recover` | Inspect incomplete app migrations |
| `saz migrate recover --verify` | Verify applied app migrations against up checksums |
| `saz migrate recover --version N --mark-applied` | Resolve an incomplete migration after verifying its up changes are present |
| `saz migrate recover --version N --delete-failed` | Remove an incomplete entry after verifying its up changes are absent |

## Guardrails

- PostgreSQL 15 is Supported; SQLite migration apply is Experimental (see [the support contract](../../docs-site/docs/status.md)).
- A failure in a `txmode none` migration can leave partial changes. Inspect the database before choosing a recovery action.
- Legacy `schema_migrations` and `gosaz_migration_checksums` ledgers are incompatible with the native engine. Before using it on a pre-v1 database, back up required data, recreate the database/schema, and reapply the single-file migrations; the engine does not adopt old rows.
- Do not edit an applied migration. The ledger records a SHA-256 up checksum and blocks changed or missing applied files.
- `saz migrate fake`, `force`, and `baseline` are unavailable with the native ledger. `saz migrate squash` is not implemented.

## References

- [Detailed migration and recovery guide](references/migrations.md)
