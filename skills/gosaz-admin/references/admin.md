# Admin Interface Reference

## Registration & Site Wiring

`admin.Register(&admin.Config[T]{...})` constructs an `orm.Manager[T]` from `T.Meta().TableName` automatically and registers it on `admin.DefaultSite` (or use `admin.RegisterWithSite(site, cfg)`).

```go
adminSite := admin.DefaultSite
adminSite.Title = "Store Admin"
uiCfg := adminSite.GetUIConfig()
uiCfg.Prefix = "/admin"
// Optional: serve prebuilt static assets instead of embedded UI
// uiCfg.Source = admin.UISourceStatic
// uiCfg.StaticDir = "./admin/ui/dist"
adminSite.WithUIConfig(uiCfg)
adminSite.SetDB(database)

if err := adminSite.UseDatabaseStores(ctx); err != nil {
	return err
}

srv.RegisterRoutes(func(r *server.Router) {
	r.Mount("/admin", adminSite.Handler())
})
```

`UseDatabaseStores` persists admin bearer tokens, login lockout attempts, saved views, and change history (`gosaz_admin_log`) in the database instead of process memory.

## `admin.Config[T]` Options (`admin/core/config.go`)

- `Group string` — sidebar group (app) label; defaults to the Go package name of `T` (e.g. `app/catalog` -> `"Catalog"`); set `Group: "Sales"` to override

### List View
- `ListDisplay []admin.Field`
- `ListDisplayLinks []admin.Field`: record links by column name. Nil uses the first visible column. An empty slice disables record links.
- `ListFilter []admin.Field`
- `SearchFields []admin.Field`
- `Ordering []admin.Field`
- `SortableBy []admin.Field`: columns that users and API clients can sort. Nil allows schema fields. An empty slice disables requested sorting. `Ordering` still supplies the default.
- `Filters []admin.Filter[T]` (custom filter implementations)
- `ListPerPage int`, `ListMaxShowAll int`
- `ListSelectRelated []string`, `ListPrefetchRelated []string`: ORM relation names to eager-load on the paginated list queryset.

### Forms & Fieldsets
- `Fields []string`, `Exclude []string`, `ReadOnlyFields []string`
- `AutocompleteFields []string`: relation selectors fetch suggestions after the user enters a search term.
- `RawIDFields []string`: to-one relations accept an ID directly. Raw ID takes precedence if both options name the same relation.
- `Fieldsets []admin.Fieldset[T]` — `{Name, Fields, Collapsed, Description}` (or `admin.NewFieldset[T]("Name", "f1", "f2").WithCollapsed(true)`)
- `InlineRelations map[string]admin.InlineRelationConfig` (note: inline related rows are not covered by Playwright E2E per `docs-site/docs/status.md`)

## Custom Actions

```go
publishAction := admin.NewAction[blog.Article](
	"publish",
	"Publish selected articles",
	func(ctx context.Context, instances []*blog.Article) error {
		for _, a := range instances {
			a.Published = true
			if err := blog.ArticleObjects.Update(ctx, a); err != nil {
				return err
			}
		}
		return nil
	},
)
```

`ExecuteAction` checks per-object `HasChangePermission` and populates `BulkActionResponse.Errors` (`invalid_id`, `not_found`, `permission_denied`). The REST handler returns `200` when all succeed, `207` on partial success, or `400` when all items fail.

## Per-Object Permissions & Hooks

```go
cfg := &admin.Config[orders.Order]{
	HasAddPermission: func(ctx context.Context, a *admin.Admin[orders.Order], user interface{}) bool {
		return true
	},
	HasChangePermission: func(ctx context.Context, a *admin.Admin[orders.Order], user interface{}, obj *orders.Order) bool {
		return obj == nil || obj.Status != "finalized"
	},
	HasDeletePermission: func(ctx context.Context, a *admin.Admin[orders.Order], user interface{}, obj *orders.Order) bool {
		return obj == nil || obj.Status == "draft"
	},
	GetQueryset: func(ctx context.Context, a *admin.Admin[orders.Order], qs orm.QuerySet[orders.Order]) (orm.QuerySet[orders.Order], error) {
		return qs, nil
	},
}
```

## Custom Login Authenticator

Configure a custom authenticator with `adminSite.SetLoginAuthenticator(...)` (implementing `rest.LoginAuthenticator`). It runs first on login; if it returns `rest.ErrInvalidLogin` and `GOSAZ_ADMIN_USERNAME` / `GOSAZ_ADMIN_PASSWORD` are set, login falls back to those env credentials (unset them to disable fallback).

## Workbench API & History

- `GET <admin api>/activity` (auth required): query params `limit` (default 50, 1–200, else 400 `invalid_limit`), `offset` (`>= 0`, else 400 `invalid_offset`), optional `model`. Returns `{results, count, limit, offset}` filtered to models the user can view, with hidden/excluded fields stripped; returns an empty list when no history manager is configured. Reads at most the 1000 most recent history entries, so `count` and paging cover only that window.
- Update history (`buildChangeDiffJSON` in `admin/core/admin_crud.go`): records only changed, non-hidden fields as `{"field": {"old": ..., "new": ...}}`; legacy flat-map entries remain readable and filtered.
- Model metadata `fieldsets` (`admin/core/metadata.go`, `metadata_builder.go`): includes `name`, `fields`, `collapsed`, and `description` from `Config.Fieldsets`. Empty fieldsets are omitted.
- `GET <admin api>/config` (`admin/api/rest/metadata_handlers.go`): returns site `title` (default `"Gosaz Admin"`) and `version` (the `github.com/gosaz-dev/gosaz` module version from build info, else `"dev"`).
