# Migrations Guide

Forge reconstructs schema state from `migrations/` and generates one `<version>_<name>.sql` file per change. `makemigrations` does not need a database connection.

## Generate

```bash
forge makemigrations initial --auto --models ./app/blog --with-down
forge makemigrations add_index --empty
```

Use `--models` for the package containing the complete model set; AST parsing is non-recursive. `--auto` generates SQL from model diffs, `--empty` creates a manual migration, and `--with-down` adds an optional rollback section. `--verbose` is reserved for future generation diagnostics.

An SQL file contains up statements first, then an optional down section:

```sql
CREATE INDEX widgets_name_idx ON widgets (name);

-- forge:down
DROP INDEX widgets_name_idx;
```

Add `-- forge:txmode none` in the header to execute without a per-file transaction. This is for PostgreSQL commands that cannot execute in a transaction, such as `CREATE INDEX CONCURRENTLY`; SQLite rejects this mode. The checksum covers transaction mode and up SQL. Treat files as immutable after application.

## Apply, inspect, recover

```bash
forge migrate up --dry-run
forge migrate up
forge migrate status
forge migrate rollback --steps 1
forge migrate recover
forge migrate recover --verify
```

`migrate up` (and `migrate to <version>`) executes four streams in order: embedded framework migrations, identity migrations when `identity.enabled` is true, audit migrations, then application migrations. They maintain separate migration state (pinned to `--schema` / `public` on PostgreSQL). `--direct-dsn`, `--lock-wait`, `--ddl-lock-timeout`, and `--statement-timeout` apply across all streams; PostgreSQL write checks reject recovery/read-only targets and each stream uses a database/schema/table-keyed advisory lock.

The app ledger records progress, status, execution order, and up checksums in `forge_migrations`. On failure, inspect the database and incomplete ledger entry. Use `recover --version N --mark-applied` only after verifying all up changes are present; use `--delete-failed` only when they are absent. Non-transactional migrations may have partial effects. Rollback requires down SQL and runs in reverse application order.

`migrate up` blocks detected destructive operations unless `--allow-destructive` is set. It blocks pending versions lower than an applied version unless `--allow-out-of-order` is set. Review both cases before opting in.

## Pre-v1 ledger transition

The native engine does not convert or adopt legacy `schema_migrations` or `forge_migration_checksums` tables. Before running it against a database used by the old engine, back up required data, recreate the database/schema, and reapply the single-file migrations. The engine stops when it detects the old tables. See the [public migration guide](../../../docs-site/docs/migrations.md).

SQLite migration apply is experimental. Many schema changes require a hand-written table rebuild; inspect the SQL and run one migration process at a time.
