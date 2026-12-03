---
sidebar_position: 2
title: Go admin panel model configuration
sidebar_label: Admin Model Configuration
description: Configure Forge admin models with typed fields, permissions, and actions.
image: /social-card.png
---

# Admin Model Configuration

`admin.Config[T]` controls a registered model. Pass a pointer to `admin.Register` for the default site or `admin.RegisterWithSite` for a specific site.

```go
_, err := admin.RegisterWithSite(site, &admin.Config[models.Product]{
    VerboseName: "Product",
    ListDisplay: []admin.Field{admin.Computed("name"), admin.Computed("price")},
    SearchFields: []admin.Field{admin.Computed("name")},
    ListFilter: []admin.Field{admin.Computed("active")},
    Ordering: []admin.Field{admin.Computed("-created_at")},
    ListPerPage: 25,
    ReadOnlyFields: []string{"created_at"},
    HasChangePermission: func(ctx context.Context, modelAdmin *admin.Admin[models.Product], user interface{}, obj *models.Product) bool {
        return user != nil && obj != nil
    },
    Actions: []admin.Action[models.Product]{
        {
            Name: "restock",
            Label: "Restock",
            Confirmation: "Restock selected products?",
            Handler: func(ctx context.Context, products []*models.Product) error {
                // Update selected model instances here.
                return nil
            },
        },
    },
})
```

Use generated field references such as `models.ProductFieldsInstance.Name` when available. `admin.Computed("field_path")` provides an `admin.Field` for a named path. A leading `-` in an ordering path requests descending order.

| Option | Type | Purpose |
| :--- | :--- | :--- |
| `Group` | `string` | Sidebar group (app) label; defaults to the Go package name of `T` (e.g. models in `app/catalog` appear under `"Catalog"`). Set `Group: "Sales"` to override |
| `ListDisplay` | `[]admin.Field` | Columns |
| `ListDisplayLinks` | `[]admin.Field` | Columns linked to the record. Nil uses the first visible column. An empty slice disables links. |
| `SortableBy` | `[]admin.Field` | Allowed user and API sort fields. Nil allows schema fields. An empty slice disables requested ordering. |
| `SearchFields` | `[]admin.Field` | Search paths |
| `ListFilter` | `[]admin.Field` | Filter paths |
| `Ordering` | `[]admin.Field` | Default sort paths |
| `ListPerPage` | `int` | Default page size when the request omits `page_size` |
| `ListSelectRelated`, `ListPrefetchRelated` | `[]string` | ORM relation names to eager-load on the paginated list queryset |
| `Fields`, `Exclude` | `[]string` | Form field allowlist and exclusions. Exclusions win. |
| `RawIDFields` | `[]string` | To-one relations that accept an ID directly |
| `AutocompleteFields` | `[]string` | Relations that fetch suggestions after the user enters a search term |
| `ReadOnlyFields` | `[]string` | Non-editable form fields |
| `Fieldsets` | `[]admin.Fieldset[T]` | Grouped form sections |
| `Actions` | `[]admin.Action[T]` | Bulk actions |

`HasAddPermission` takes `(context.Context, *admin.Admin[T], interface{})`. `HasViewPermission`, `HasChangePermission`, and `HasDeletePermission` additionally take `*T`. Dashboard layout is configured separately with `core.SetDashboard`.

Relation widget options accept the relation name or its foreign key field name. If both options name the same to-one relation, the raw ID input takes precedence. Set `SearchFields` on the related admin to control autocomplete matching. Suggestions respect the related admin's view permissions. Eager-loaded associations are available in Go list results. The list API exposes relation IDs and permission-checked labels.

## Fieldsets in Metadata

Model metadata (`GET /api/meta/{model}`) includes a `fieldsets` array built from the static `Config.Fieldsets` slice. Each entry has `name`, `fields`, and optional `collapsed` and `description` properties.

- Hidden, excluded, operation-only, and unknown fields are stripped from each fieldset.
- Fieldsets whose fields are all excluded are omitted from the response.

## Site Configuration Endpoint

`GET /api/config` (under the admin mount prefix) returns the site `title` (defaults to `"Forge Admin"`) and `version` (resolved from the `github.com/gosaz-dev/gosaz` module version in Go build info, or `"dev"` when unavailable or unset), along with the current user, registered plugins, environment, and configured dashboard layout.
