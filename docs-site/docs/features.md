---
sidebar_position: 40
title: Forge Go framework features
sidebar_label: Features
description: Forge features by category, covering the schema DSL, code generation, ORM, migrations, FilterSets, admin UI, REST API, auth, server, and CLI.
image: /social-card.png
---

# Features

This page maps Forge packages and commands to their detailed guides. The [support contract](./status.md) is the source of truth for support tiers, database coverage, and exclusions.

## Schema and code generation

Models use functional builders such as `schema.StringField`, `schema.ForeignKeyField`, `schema.GeneratedColumn`, and `schema.ChoicesOpts`. Schema metadata covers database columns, indexes, cascade behavior, validation, and lifecycle hooks including `BeforeCreate`, `BeforeSave`, `Clean`, and `AfterSave`. `forge generate` writes `<Model>Objects`, `<Model>FieldsInstance`, and optional REST code; generated managers require an auto-increment `int64` primary key named `id`.

See the [models guide](/docs/models) and [code generation guide](/docs/codegen).

## ORM and database access

Generated fields provide typed comparisons and ordering, while `orm.And`, `orm.Or`, and `orm.Not` compose expressions. Forge also accepts names at run time through `orm.Where`, `orm.F`, string aggregates, `OrderBy`, and relation loaders, so invalid dynamic names are reported during query construction or execution rather than by the compiler. `Distinct`, `Select`, `Only`, `Defer`, `Values`, `ValuesList`, `Annotate`, `BulkUpdate`, and `UpdateBuilder` are supported; grouped aggregates, set operations, window functions, recursive CTEs, and full-text search are not implemented.

`SelectRelated` loads foreign keys and one-to-one relations with joins, and `PrefetchRelated` loads many-to-many and reverse relations with additional queries. Raw SQL is available through the `*sql.DB` embedded in `db.DB` and through `Manager.RawQuery` and `Manager.RawExec`; transactions use `db.WithTx`, `Manager.WithTx`, and savepoints.

See the [ORM guide](/docs/orm) and [support contract](./status.md#orm-operations).

## Migrations

`forge makemigrations <name> --auto --models <dir>` compares model definitions with migration SQL history and writes a numbered SQL file. `forge migrate up`, `rollback`, `status`, `show`, `lint`, `baseline`, and `recover` operate on the native migration ledger; `squash` returns `NotImplemented`. Migration files use SHA-256 checksums, and an optional `-- forge:down` section defines rollback SQL.

See the [migrations guide](/docs/migrations) and [CLI reference](/docs/cli).

## Filters

`FilterSet` parses query parameters into a filter AST, validates allowed fields, and converts the AST to ORM expressions for text, numeric, date, boolean, null, and set lookups. `QueryOptimizer.Optimize` returns a heuristic `QueryPlan` with an estimated cost and a strategy name, but it does not rewrite or execute `FilterSet` queries automatically.

See the [filters guide](/docs/filters).

## Admin

The admin registry configures list columns, search fields, filters, forms, actions, exports, and per-object permissions. The React admin supports saved views, CSV and JSON export, change history, inline related rows, themes, and bulk actions; its search uses configured field lookups rather than a database full-text search index. `Site.RegisterPlugin` adds server-driven admin pages, while the separate `registry.RegisterPlugin` API for admin and API plugins returns `NotImplemented`.

See the [admin guide](/docs/admin/overview) and [admin UI guide](/docs/admin/ui).

## REST API

`BaseViewSet`, serializers, and `api.Router` provide CRUD routes, field validation, page-number pagination, filtering, ordering, and custom actions. Authentication implementations include token, session, JWT, Basic, and API-key authentication; permission classes and per-user or anonymous throttles can be attached to a viewset. Parsers, renderers, content negotiation, versioning, and OpenAPI route metadata are configurable, with the current limits described in the API guides.

See the [REST API overview](/docs/api/overview) and [API reference](/docs/api-reference).

## Identity and authentication

The identity packages provide users, groups, permissions, password hashing, sessions, tokens, and authentication backends. `PasswordService` enforces configured length and character-class checks when changing or resetting a password. Identity records expose lock fields and reject users already marked as locked, but `IdentityConfig.LockoutConfig` is not wired to an automatic failed-login counter; the admin login has its own database-backed IP and username lockout.

See the [identity guide](/docs/identity) and [authentication guide](/docs/api/authentication).

## Server and middleware

`server.NewServer` installs request IDs, error handling, logging, sessions, and CSRF support. Other middleware includes timeouts, CORS, gzip compression, security headers, and rate limiting. The server can mount a configured static directory at `/static`, expose health, readiness, and liveness routes, and shut down on `SIGINT` or `SIGTERM` through `StartWithGracefulShutdown`.

The optional metrics endpoint returns server uptime only. The pprof routes are mounted at `/debug` only when both debug mode and `server.enable_profiling` are enabled.

See the [server guide](/docs/server/overview) and [deployment guide](/docs/deployment), which covers one or more application instances.

## Logging and errors

The logging package supports structured levels, console and file outputs, JSON formatting, stack-trace settings, and sampling through `log.NewBuilder().Sampling`. Remote log output returns `NotImplemented`. Error handling includes RFC 7807 problem responses, request IDs, configurable sanitization, and idempotency middleware; `NewDatabaseStore` stores idempotency records in PostgreSQL or SQLite, while `InMemoryStore` is intended for tests and single-process use.

See the [logging guide](/docs/config/logging), [error settings](/docs/config/errors), and [support contract](./status.md#migrations-api-admin-and-identity).

## CLI

The `forge` command creates projects and apps, generates model and API code, manages migrations, starts the development server, creates a superuser, runs tests and static analysis, and provides a small interactive shell. `forge auth` scaffolds `app/auth`; `forge add service --inject` writes a manual wiring placeholder rather than injecting the service automatically.

See the [CLI reference](/docs/cli).

## Configuration

Configuration covers database connections and pool limits, server addresses and timeouts, application and session secrets, CSRF, trusted proxies, logging, health routes, metrics, profiling, and static files. Production validation rejects missing or reused secrets and debug mode before the server starts listening.

See the [configuration guide](/docs/config/overview) and [security settings](/docs/config/security).

## Extension points

Public extension points include validators, middleware, serializers, filters, admin actions, authentication backends, health checks, and admin login authenticators. Custom schema field registration and `UIOverrides` are experimental, and code generation and migrations do not understand custom field types. The unsupported plugin registry and analytic query features are listed in the [support contract](./status.md#not-in-this-release).
