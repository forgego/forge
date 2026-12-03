---
sidebar_position: 11
title: Go OpenAPI document generation
sidebar_label: OpenAPI
description: Generating and serving an OpenAPI 3.0 document with api/docs and api.DocsRoutes.
image: /social-card.png
---

# OpenAPI

The `github.com/gosaz-dev/gosaz/api/docs` package generates and serves an OpenAPI 3.0 document. When you pass routes via `WithRoutes(api.DocsRoutes(apiRouter.Routes()))`, `OpenAPIGenerator.Generate()` populates `paths` and `components.schemas` (`<resource>`, `<resource>Input`, `<resource>List`, and `Problem`) along with standard success and error responses. Without `WithRoutes(...)`, the document contains only the `info` block and an empty `paths` object.

`api.DocsRoutes` copies `Method`, `Path`, `Resource`, `Action`, and `Detail` from the router's `RouteDescriptor` entries, leaving `Fields` and `Security` empty for callers to populate manually on each `docs.Route`.

## Serving the document

```go
import (
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/docs"
)

routes := api.DocsRoutes(apiRouter.Routes())
for i := range routes {
	if routes[i].Resource == "products" {
		routes[i].Fields = []docs.Field{
			{Name: "id", Type: "integer"},
			{Name: "name", Type: "string", Required: true},
			{Name: "price", Type: "number", Required: true},
		}
	}
}

generator := docs.NewOpenAPIGenerator("Shop API", "1.0.0").WithRoutes(routes)
generator.Description = "Catalog and orders"
router.Get("/api/openapi.json", generator.Handler())
```

`GET /api/openapi.json` serves the generated OpenAPI 3.0 JSON, including:

- `paths`: operations grouped by normalized path with path parameters extracted from `{param}` segments, JSON request bodies referencing `#/components/schemas/<resource>Input` for `POST`/`PUT`/`PATCH`, success responses (`201` for create, `204` for delete, `200` otherwise), and error responses (`400`, `401`, `403`, `404`, `500`) referencing `#/components/schemas/Problem`.
- `components.schemas`: `<resource>` (omitting `WriteOnly` and `Hidden` fields), `<resource>Input` (including `WriteOnly`, omitting `Hidden`, with `required` list), `<resource>List` (paginated `count`/`next`/`previous`/`results`), and `Problem`.
- `components.securitySchemes`: populated automatically for any scheme names listed in `Route.Security`.

`generator.Generate()` returns the same document as a `*docs.OpenAPISpec`, which you can customize further before encoding.

## Next Steps

- **[Platform Security](/docs/server/security/)**: Protecting endpoints with CSRF, CORS, and session cookies.
- **[Full Framework Features](/docs/features/)**: Complete capability matrix.
