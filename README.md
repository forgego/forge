<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/logo-dark.svg">
  <img src=".github/assets/logo.svg" alt="Gosaz" width="96">
</picture>

# Gosaz

**The batteries-included web framework for Go.**

*Gosaz* (pronounced go-SAZ, rhymes with jazz) comes from Persian *saz*, "maker".

Define a model once. Gosaz generates typed queries, SQL migrations,<br>
a REST API and an admin panel for it.

[![Tests](https://github.com/gosaz-dev/gosaz/actions/workflows/test.yml/badge.svg?branch=master)](https://github.com/gosaz-dev/gosaz/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/gosaz-dev/gosaz.svg)](https://pkg.go.dev/github.com/gosaz-dev/gosaz)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[Documentation](https://gosaz-dev.github.io/gosaz/) ·
[Quickstart](https://gosaz-dev.github.io/gosaz/docs/quickstart/) ·
[Example app](examples/ecommerce/) ·
[Support contract](docs-site/docs/status.md)

</div>

> [!WARNING]
> **Early development / beta (`v0.3.x`):** Gosaz is under active development. APIs can still change between releases and bugs or rough edges are expected — review the [support contract](docs-site/docs/status.md) before relying on it in production.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/admin-products-dark.png">
  <img src=".github/assets/admin-products.png" alt="The Gosaz admin listing products from the ecommerce example">
</picture>

## Why Gosaz

Go gives you excellent building blocks, and then you wire the same pieces
together for every project: models, queries, migrations, an admin, an API.
Gosaz takes the approach Django made popular and brings it to Go. You write
the schema, and the rest is generated or configured from it, as ordinary Go
code you can read and change. The support matrix in [status](docs-site/docs/status.md)
is the canonical source of truth for capability tiers and verification evidence.

- **Schema-first models.** Fields, indexes, relations and hooks live in one Go
  definition per model.
- **Typed queries.** `saz generate` writes a manager and typed field accessors
  for each model, so a misspelled column is a compile error.
- **Migrations from your models.** `saz makemigrations --auto` compares your
  models with the migration history and writes the SQL. Each file applies in
  one transaction, and data changes can be written as Go migrations.
- **Built-in admin.** ([partially tested](docs-site/docs/status.md)) A React admin with search, filters, saved views, bulk
  actions, change history and per-object permission hooks. Saved views, change
  history, admin tokens and sessions always live in the database, so several
  instances can share them.
- **REST API layer.** ([partially tested](docs-site/docs/status.md)) ViewSets, serializers, pagination, throttling and an
  OpenAPI document, modelled on Django REST Framework.
- **Secure defaults.** Password hashing, sessions, CSRF protection, secure
  cookies in production and a rate-limited admin login. CORS and request
  rate-limiting middleware are available to add.

> [!NOTE]
> Gosaz is pre-1.0 (v0.3.x) and its API may still change between minor
> releases. PostgreSQL 15 is supported; SQLite is [partially tested](docs-site/docs/status.md)
> (migration apply is [experimental](docs-site/docs/status.md)). The
> [support contract](docs-site/docs/status.md) lists what
> is verified in CI, what is partial, what is excluded, and the stability
> policy.

## A quick look

A model:

```go
package catalog

import "github.com/gosaz-dev/gosaz/schema"

type Product struct {
	schema.BaseSchema
}

func (Product) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(200)),
		schema.Float64Field("price", schema.Required()),
		schema.BoolField("is_active", schema.Default(true)),
	}
}

func (Product) Meta() schema.Meta {
	return schema.Meta{TableName: "products"}
}
```

A typed query, using the code `saz generate` writes for it:

```go
p := catalog.ProductFieldsInstance

qs, err := catalog.ProductObjects.Filter(orm.And(p.IsActive.Eq(true), p.Price.Lte(150)))
if err != nil {
	return err
}
products, err := qs.OrderBy(p.Price.Desc()).Limit(20).All(ctx)
```

An admin page for it:

```go
admin.Register(&admin.Config[catalog.Product]{
	ListDisplay:  []admin.Field{p.Name, p.Price, p.IsActive},
	SearchFields: []admin.Field{p.Name},
})
```

## Try the example app

The [ecommerce example](examples/ecommerce/) has 57 models across 10 apps,
with the admin and REST API wired up. Docker runs it with PostgreSQL:

```bash
git clone https://github.com/gosaz-dev/gosaz.git
cd gosaz/examples/ecommerce
docker compose up --build
```

Then open <http://localhost:8020/admin/> and sign in as `admin` / `admin123`.
Those demo credentials are set in the example's `main.go`; do not reuse them.

## Install

Install the `saz` command:

```bash
go install github.com/gosaz-dev/gosaz/cmd/saz@latest
```

Add the framework to an existing module:

```bash
go get github.com/gosaz-dev/gosaz@latest
```

Gosaz needs Go 1.26.11 or later.

## Start a project

Applying migrations to SQLite is [experimental](docs-site/docs/status.md). Use `--database postgres` for
anything you deploy; see the [deployment guide](https://gosaz-dev.github.io/gosaz/docs/deployment/)
before going to production.

```bash
saz new myapp --database sqlite --template simple --docker=false
cd myapp
saz add app blog --example
saz generate --models ./app/blog --output ./app/blog
saz makemigrations initial --auto --models ./app/blog
saz migrate up
```

SQLite keeps this example self-contained. The
[quickstart](https://gosaz-dev.github.io/gosaz/docs/quickstart/) covers the next
steps, and `saz --help` lists every command.

## Documentation

- [User documentation](https://gosaz-dev.github.io/gosaz/): models, ORM,
  migrations, admin, REST API, configuration.
- [AI Agent Skills](skills/) and [llms.txt](https://gosaz-dev.github.io/gosaz/llms.txt) for coding agents (Claude Code, Codex, Cursor, OpenCode, Gemini CLI).
- [Design](docs/DESIGN.md), [product requirements](docs/PRD.md) and
  [roadmap](docs/ROADMAP.md) for how Gosaz is built and where it is going.
- [Contributor docs index](docs/README.md).

## Contributing

Bug reports, questions and pull requests are welcome. Read
[CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. For release
lifecycle and compatibility guarantees, see
[versioning and support](docs-site/docs/contributing/versioning-and-support.md).
To report a vulnerability, follow [SECURITY.md](SECURITY.md) instead of opening
an issue.

## License

Gosaz is released under the [MIT License](LICENSE).
