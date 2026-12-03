---
name: gosaz-models
description: Define and update Gosaz data models using `github.com/gosaz-dev/gosaz/schema` functional builders, relations, `Meta` constraints/indexes, and `ModelHooks`. Use when creating or modifying model structs, fields, relations, constraints, or lifecycle hooks. Do NOT use for querying models with `QuerySet`/`Manager` (use `gosaz-orm`) or running SQL migrations (use `gosaz-migrations-schema`).
license: MIT
compatibility: Go 1.26.11+, github.com/gosaz-dev/gosaz v0.3.x
metadata:
  author: gosaz-dev
  version: "0.2"
---

# Gosaz Models

Models are defined in Go using `github.com/gosaz-dev/gosaz/schema` functional builders. `saz generate` AST-parses the model file and emits `<Model>Generated`, `<Model>Objects`, and `<Model>FieldsInstance` in `gen.go`.

## Golden Path

```go
package blog

import "github.com/gosaz-dev/gosaz/schema"

type Post struct {
	PostGenerated
}

func (Post) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required(), schema.MaxLength(200)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(200)),
		schema.TextField("body", schema.Required()),
		schema.BoolField("published", schema.Default(false)),
		schema.TimeField("created_at", schema.AutoNowAdd()),
		schema.TimeField("updated_at", schema.AutoNow()),
	}
}

func (Post) Meta() schema.Meta {
	return schema.Meta{
		TableName: "posts",
		OrderBy:   []string{"-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_posts_published", Fields: []string{"published"}},
		},
	}
}

func (Post) Relations() []schema.Relation { return nil }
func (Post) Hooks() *schema.ModelHooks  { return nil }
```

## Hard Guardrails

- **Embed `<Model>Generated`**, which embeds `schema.BaseSchema` and gives your struct typed fields and `json`/`db`/`validate` tags.
- **Same-file rule**: `Fields()`, `Meta()`, `Relations()`, and `Hooks()` must live in the same `.go` file as the model struct (`codegen/ast_parser.go` parses each file independently).
- **Functional builders only**: Use `schema.StringField("name", schema.Required(), schema.MaxLength(100))` — never fluent `.Build()` chains (they do not exist).
- **`int64` `id` PK required for `Manager` & `--api`**: `orm.Manager.Create` returns `NotImplemented` for non-integer keys, and `saz generate --api` requires a single auto-increment `int64` primary key named `id`.
- **Hook execution order**: `BeforeCreate`/`BeforeUpdate` -> `BeforeSave` -> `Clean` -> SQL -> `AfterCreate`/`AfterSave` (`orm/hook_order_contract_test.go`). `Clean` takes `func(instance interface{}) error` (no `context.Context`); there is no `Validate` hook on `schema.ModelHooks`.
- **Relations are not auto-added as struct fields**: `saz generate` does not add `post.Author` or `user.Posts` fields to `<Model>Generated`; declare relation struct fields manually if you load them with `SelectRelated` / `PrefetchRelated`.
- **After every model edit**: Run `saz generate --models ./app/<pkg> --output ./app/<pkg>`, then `saz makemigrations <name> --auto --models ./app/<pkg>` and `saz migrate up`.

## References

- [Models, Meta & constraints](references/models.md)
- [Field constructors & SQL types](references/fields.md)
- [Relations & cascade options](references/relations.md)
- [Lifecycle hooks & validation](references/hooks.md)
