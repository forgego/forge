---
name: gosaz-api
description: Build REST APIs in Gosaz using `github.com/gosaz-dev/gosaz/api` ViewSets, serializers, routers, authentication, permissions, throttling, pagination, and `saz generate --api`. Use when creating REST endpoints, serializers, viewsets, or OpenAPI metadata. Do NOT use for the `/admin` UI (use `gosaz-admin`) or ORM queries outside HTTP handlers (use `gosaz-orm`).
license: MIT
compatibility: Go 1.26.11+, github.com/gosaz-dev/gosaz v0.3.x
metadata:
  author: gosaz-dev
  version: "0.2"
---

# Gosaz REST API

Gosaz's REST layer (`api/`) is modelled on Django REST Framework: serializer factories, `ViewSet` / `ViewSetConfig`, `api.Router`, content negotiation, authentication, permissions, throttling, and RFC 7807 problem-detail errors.

## Golden Path

### Option A: Auto-generate from Models

```bash
`saz generate --models ./app/catalog --output ./app/catalog --api
```

Requires each model in the package to have a single auto-increment `int64` primary key named `id`. Generated viewsets enable `RejectUnknownRequestFields: true`.

### Option B: Manual Serializer + ViewSet

```go
type ProductSerializer struct {
	*api.BaseSerializer
}

func NewProductSerializer() api.Serializer {
	return &ProductSerializer{BaseSerializer: api.NewBaseSerializer(nil)}
}

func (s *ProductSerializer) New() api.Serializer       { return NewProductSerializer() }
func (s *ProductSerializer) Fields() []string        { return []string{"id", "name", "price", "is_active"} }
func (s *ProductSerializer) ReadOnlyFields() []string { return []string{"id"} }
```

Register on `api.Router` and mount on `*server.Server`:

```go
apiRouter := api.NewRouter("/api/v1")
vs := api.NewBaseViewSet(NewProductSerializer, catalog.ProductObjects, &catalog.Product{})
vs.Authentication = []authentication.Authentication{authentication.NewTokenAuthentication(tokenStore)}
vs.Permissions = []permissions.Permission{permissions.IsAuthenticated{}}
apiRouter.Register("products", vs)

srv.RegisterRoutes(func(r *server.Router) {
	apiRouter.RegisterRoutes(r)
})
```

## Endpoints Registered by `apiRouter.Register("products", vs)`

- `GET /api/v1/products/` (`List`)
- `POST /api/v1/products/` (`Create`)
- `GET /api/v1/products/{id}` (`Retrieve` — no trailing slash)
- `PUT /api/v1/products/{id}` (`Update`)
- `PATCH /api/v1/products/{id}` (`PartialUpdate`)
- `DELETE /api/v1/products/{id}` (`Destroy`)

## Hard Guardrails

- **Always override `New() api.Serializer`** on custom serializer structs and pass `nil` (or initial data map) to `api.NewBaseSerializer(nil)`.
- **`Router.Register` validates at startup**: It checks that the viewset's queryset/manager implements the operations it routes and **panics on mismatch**; set `ReadOnly: true` for read-only resources (`docs-site/docs/api/data-access.md`).
- **Field contract & unknown keys**: Generated viewsets set `RejectUnknownRequestFields: true` (400 on unknown keys). Declare write-only inputs in `WriteOnlyFields()`, read-only fields in `ReadOnlyFields()`, and hidden fields in `ExcludeResponseFields()` (`docs-site/docs/api/field-contract.md`).
- **Mount via `srv.RegisterRoutes(...)`**: It is a method on `*server.Server`, not a package function. `api.Router` does not have a `.Use()` middleware method.
- **No automatic `?search=` on `BaseViewSet`**: `BaseViewSet.List` ignores `?search=`; wire `api/filters.SearchFilter` explicitly when needed.
- **OpenAPI**: `api/docs/openapi.go` generates OpenAPI 3.0 `paths` and `components.schemas` (`<resource>`, `<resource>Input`, `<resource>List`, `Problem`) when `WithRoutes(api.DocsRoutes(apiRouter.Routes()))` is called; field schemas and security require populating `Route.Fields` and `Route.Security` manually (without routes, only the `info` block is emitted).

## References

- [REST API, serializers, auth, permissions & errors](references/rest-api.md)
