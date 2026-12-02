---
sidebar_position: 4
title: Go admin panel list filters and saved views
sidebar_label: Admin List Filters & Saved Views
description: Configure typed admin list filters and saved views.
image: /social-card.png
---

# Admin List Filters & Saved Views

`ListFilter` accepts `[]admin.Field`, not field name strings. Prefer the generated field references for your model; `admin.Computed` also supplies a field path.

```go
_, err := admin.RegisterWithSite(site, &admin.Config[models.Order]{
    ListFilter: []admin.Field{
        admin.Computed("status"),
        admin.Computed("created_at"),
    },
})
```

The UI builds filters from the registered model metadata. Saved views can store a user's search term, filters, ordering, and displayed columns. The server exposes `GET/POST /admin/api/saved-views/{model}` and `DELETE /admin/api/saved-views/{model}/{id}` when mounted under `/admin`. For database-backed saved views, apply framework store migrations with `forge migrate up`. Existing views start with an empty search term.

Boolean filters offer All, Yes, and No. Date and datetime filters use From and To date inputs; there are no date-range presets. Numeric filters use Min and Max inputs. Choice filters show the configured choices without per-choice matching counts. Relation filters currently use a plain text input on the list page; that input does not offer debounced related-object search.
