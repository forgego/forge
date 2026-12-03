---
title: "Django for Go: Forge compared with Django"
sidebar_label: Coming from Django
description: How Django models, migrations, QuerySets, admin, DRF, auth, hooks, and FilterSets map to Forge in Go, what differs, and what Forge lacks.
image: /social-card.png
---

# Coming from Django

This page is for developers familiar with Django and Django REST Framework (DRF) who are picking up Forge in Go. Forge covers schema-defined models, generated type-safe QuerySets, SQL migrations, a built-in admin panel, and a REST API layer, but it relies on a `forge generate` code generation step instead of runtime model discovery and leaves out several Django ecosystem features. The [support contract](../status.md) lists what is supported, partially tested, experimental, or not implemented.

## Concept mapping

| Django concept | Forge equivalent | Documentation |
| --- | --- | --- |
| Models (`models.Model`) | Go structs embedding `<Model>Generated` and implementing `schema.Schema` (`Fields()`, `Relations()`, `Meta()`, `Hooks()`) using functional field constructors (`schema.StringField`, `schema.Int64Field`, etc.) | [Models & Schema DSL](../models.md) |
| `makemigrations` / `migrate` | `forge makemigrations` (AST-based model diffs to single-file SQL migrations) and `forge migrate up`, `status`, `rollback`, and `recover`. Supported on PostgreSQL; SQLite migration apply is [experimental](../status.md). | [Migrations & Disaster Recovery](../migrations.md) |
| `QuerySet` and `objects` managers | Generated `<Model>Objects` managers (`orm.Manager`) and lazy, immutable `orm.QuerySet` with generated typed field expressions (`Filter`, `Exclude`, `OrderBy`, `SelectRelated`, `PrefetchRelated`, `Count`, `Exists`, scalar `AggregateValues`) | [Type-Safe ORM & QuerySets](../orm.md) |
| Django admin (`admin.site.register`, `ModelAdmin`) | `admin.Site` with `admin.Register` / `admin.RegisterWithSite` and `admin.Config[T]`, serving a bundled React admin UI and admin REST API ([partially tested](../status.md)) | [Admin Console Overview](../admin/overview.md) |
| Django REST Framework serializers and viewsets | `api.ModelSerializer` / `api.BaseSerializer`, `api.BaseViewSet`, and `api.Router`, with optional code generation via `forge generate --api` ([partially tested](../status.md)) | [REST API Framework Overview](../api/overview.md), [ModelSerializers & Validation](../api/serializers.md), [ViewSets & Endpoint Handlers](../api/viewsets.md) |
| Authentication (`django.contrib.auth` and DRF auth classes) | Built-in `identity` package (users, password hashing, sessions, tokens, groups, and permissions; supported on PostgreSQL) and `api/authentication` classes (`TokenAuthentication`, `SessionAuthentication`, `JWTAuthentication`, `BasicAuthentication`, `APIKeyAuthentication`) | [Identity](../identity.md), [Authentication](../api/authentication.md) |
| Model signals (`pre_save`, `post_save`, `pre_delete`, `post_delete`) and `clean()` | Model lifecycle hooks returned from `Hooks() *schema.ModelHooks`: `BeforeCreate`, `AfterCreate`, `BeforeUpdate`, `AfterUpdate`, `BeforeSave`, `AfterSave`, `BeforeDelete`, `AfterDelete`, and `Clean` | [Lifecycle Hooks API Reference](../api-reference/hooks.md) |
| `django-filter` `FilterSet` | `filter.FilterSet[T]` (`filter.NewFilterSet[T]()`) parsing allowed HTTP query parameters into ORM expressions with explicit field and lookup allowlists (`WithSecurity`) | [Filters & FilterSets](../filters.md) |

## What is different

### Code generation (`forge generate`)

Django discovers model fields and builds managers at runtime. Forge parses Go model source files through the Go AST with `forge generate` to write typed structs, managers, field expressions, and (with `--api`) REST serializers, viewsets, and routes. Because `forge generate` inspects source without executing it, it supports a documented subset of Go expressions (see [Models & Schema DSL](../models.md) and [Code Generation](../codegen.md); [partially tested](../status.md)). Re-run `forge generate` after model changes or framework upgrades.

### Auto-increment `int64` `id` primary keys only

Forge restricts primary keys to auto-increment `int64` columns named `id`. `Manager.Create` rejects non-integer keys, `Manager.Get` takes an `int64`, and the generated REST API requires this `id` shape. UUID, string, and composite primary keys are not implemented.

### Database support

PostgreSQL 15 is the supported database exercised in CI. PostgreSQL 16+ and SQLite (`github.com/mattn/go-sqlite3`, requires cgo) are [partially tested](../status.md), and applying generated migrations to SQLite is [experimental](../status.md). MySQL, SQL Server, and other databases are not implemented.

### Pre-1.0 stability

Forge is pre-1.0 (currently the `v0.3.x` release line). Minor releases may break the public API, generated code, CLI flags, configuration keys, or migration bookkeeping. The [changelog](../changelog.md) lists breaking changes and upgrade steps.

## What Forge does not have

Where an API exists for a [not-implemented](../status.md) capability, it returns a `NotImplemented` error instead of silently doing nothing.

- Background jobs, task queues, and schedulers.
- Social login, OAuth, and OIDC providers.
- Admin file uploads (the admin API returns `415 unsupported_capability`, and file fields render read-only).
- Multiple databases, read replicas, and distributed transactions (Forge supports one database per application).
- Grouped and custom aggregates, `STDDEV`/`VARIANCE`, `orm.RegisterAggregate`, aggregates across many-to-many paths, and chaining `Aggregate` into a row query (scalar `AggregateValues` with `Count`, `Sum`, `Avg`, `Min`, and `Max` are supported).
- QuerySet set operations (`Union`, `Intersection`, `Difference`), window functions, recursive CTEs, and full-text search (not modeled in the query DSL; use raw SQL via the embedded `*sql.DB`).
- UUID, string, or composite primary keys.
- MySQL, SQL Server, or other database drivers beyond PostgreSQL and SQLite.
- GraphQL.
- Distributed caching (Redis, Memcached) or any cache shared between processes (`api/caching` is in-memory only).
- Built-in multi-tenancy.
- Admin and API plugins (`registry.RegisterPlugin` returns `NotImplemented`).
- Remote log output (only `console` and `file` log outputs are supported).
- Kubernetes manifests, Helm charts, and service mesh integration.
