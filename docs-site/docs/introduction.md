---
sidebar_position: 1
title: Introduction to the Forge Go web framework
sidebar_label: Introduction
description: Forge's layered Go architecture, use cases, schema models, code generation, ORM queries, migrations, admin UI, and REST APIs.
image: /social-card.png
---

# Introduction

Forge is a Go framework for database-backed web applications. It includes a schema package, code generation, an ORM, migrations, a REST API framework, an identity package, an HTTP server, and a React admin. The [support contract](./status.md) records the test tier and limits of each capability.

## What Forge includes

Models use functional schema builders such as `schema.StringField`. `forge generate` then writes model managers and typed field expressions. The generated expressions let the Go compiler check value types, but Forge also has run-time string APIs such as `orm.Where`, `orm.F`, and `SelectRelated`.

The ORM supports PostgreSQL and a partially tested SQLite path. The generated REST API and the admin UI are partially tested. See the [support contract](./status.md) for the exact database, primary-key, and verification limits.

## Schema and generated queries

Define the model schema in Go:

```go
// Define your schema
type Article struct {
    ArticleGenerated
}

func (Article) Fields() []schema.Field {
    return []schema.Field{
        schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
        schema.StringField("title", schema.MaxLength(200)),
        schema.TextField("content"),
        schema.TimeField("published_at", schema.AutoNow()),
    }
}
```

Run `forge generate` to create `ArticleObjects` and `ArticleFieldsInstance`. A generated field expression checks the value type at compile time:

```go
// ArticleObjects and ArticleFieldsInstance are written by `forge generate`
a := models.ArticleFieldsInstance

qs, err := models.ArticleObjects.Filter(a.Title.Contains("Go"))
if err != nil {
    return err
}
articles, err := qs.OrderBy(a.PublishedAt.Desc()).Limit(10).All(ctx)
```

## Model definitions

A model embeds its generated struct and returns its fields from `Fields()`:

```go
type User struct {
    UserGenerated
}

func (User) Fields() []schema.Field {
    return []schema.Field{
        schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
        schema.StringField("email", schema.Unique(), schema.MaxLength(255)),
        schema.StringField("name", schema.MaxLength(150)),
        schema.TimeField("created_at", schema.AutoNowAdd()),
    }
}
```

## Generated code

`forge generate` writes a manager with CRUD methods and typed field expressions. With `--api`, it also writes serializers, viewsets, and route registration. Generated REST APIs are [partially tested](./status.md).

## Schema migrations

`forge makemigrations` requires a migration name. Pass `--auto` to generate SQL from the current models and `--models` when the models are outside the default `./models` directory:

```bash
forge makemigrations add_users --auto --models ./models
forge migrate up
```

The first command compares the models with the migration SQL history and writes a numbered SQL migration. The second applies pending migrations.

## Generated APIs

`forge generate --api` writes a serializer, a viewset and route registration
for each model. Mount them on the server's router:

```go
srv.RegisterRoutes(func(router *server.Router) {
    models.RegisterAPIRoutes(router) // serves /api/v1/articles/
})
```

## Package structure

Forge separates its main responsibilities into packages:

1. `schema` defines fields, relations, metadata, and hooks.
2. `codegen` reads model definitions and writes managers, fields, and optional API code.
3. `orm` builds and executes database queries.
4. `api` and `admin` use model metadata and ORM managers to expose HTTP interfaces.
5. `server` provides routing, middleware, health endpoints, static files, and shutdown handling.

The packages depend on shared schema and database types, so this structure does not imply that every layer is independent.

## Related guides

- [Quick Start](/docs/quickstart)
- [Installation](/docs/installation)
- [Models Guide](/docs/models)
- [ORM and queries](/docs/orm)
- [Admin interface](/docs/admin/overview)
- [REST APIs](/docs/api/overview)
