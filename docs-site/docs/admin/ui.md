---
sidebar_position: 5
description: UI architecture, dashboard layout, charts, custom plugin pages, and theming.
image: /social-card.png
---

# Admin UI, dashboard, and custom plugins

The Gosaz admin frontend is a React 19 single-page application named Workbench. It communicates with the Go admin handlers through a JSON API.

## Workbench interface

### Application shell

- The sidebar shows pinned models, model groups with record counts, a model filter, and links to the dashboard, activity page, schema explorer, and registered plugins.
- The top bar contains breadcrumbs, the command-palette trigger, density and theme controls, and the user menu.
- `Ctrl+K`, `⌘+K`, or `/` outside a text input opens the command palette for records, pages, models, and quick actions.

### Keyboard shortcuts

| Shortcut | Scope | Action |
| :--- | :--- | :--- |
| `Ctrl+K` / `⌘+K` or `/` | Global | Open the command palette (on the list page, `/` focuses the list search input). |
| `j` / `k` | List page | Move row focus down / up. |
| `x` | List page | Toggle selection on the focused row. |
| `Enter` | List page | Open the record inspector for the focused row. |
| `Esc` | List page / Palette | Close the command palette or record inspector, or clear row selection. |
| `Ctrl+S` / `⌘+S` | Record page | Save changes on create or edit forms. |

### List page

- View tabs switch between saved views, and filter chips show active filters above the table.
- Opening a row displays a slide-over record inspector synchronized with the `?open=<id>` query parameter.
- Selecting rows displays a bottom action bar with the selection count, Clear, configured bulk actions, and bulk delete when permitted.

### Record page

- A side outline lists form sections, inline relations, JSON, and history. It tracks the active section and marks changes and errors.
- Modified fields are marked in place. A fixed save bar shows the unsaved-change count with discard, cancel, and save actions (`Ctrl+S` or `⌘+S`).
- Existing records include formatted raw JSON with a copy action and an audit-history section with a full-history dialog.

### Activity and schema explorer

- `/activity` lists audit-log entries by day with a model filter and pagination.
- `/registry?model=<name>` shows a registered model's fields, relations, static fieldsets, current permissions, configured actions, and API endpoints.

### Density and themes

- The density control switches between `comfortable` and `compact` and stores the choice in `localStorage`.
- The theme controls switch among light, dark, and system modes and set a primary-color preset and border radius. The default preset is Ember.

## Dashboard layout

By default, the Workbench dashboard shows record-count tiles, recent activity, and a filterable models panel. A server-driven dashboard configured with `core.SetDashboard` and `components.Chart` renders below those panels. The configuration is global; model-specific widget pinning and `Site.AddWidget` are not available.

```go
package main

import (
    "github.com/gosaz-dev/gosaz/admin/components"
    "github.com/gosaz-dev/gosaz/admin/core"
)

func SetupDashboard() {
    points := []map[string]any{
        {"name": "Mon", "orders": 4},
        {"name": "Tue", "orders": 7},
    }
    core.SetDashboard(core.DashboardConfig{
        Title: "Sales",
        Layout: components.Grid(12).WithChildren(
            components.Stats("Orders", "11", "+3").WithColSpan(4),
            components.Chart("Orders by day", "line", points).WithColSpan(8),
        ),
    })
}
```

## Dashboard components

| Component | Rendering | Common Use Case |
| :--- | :--- | :--- |
| `components.Stats(label, value, change)` | Summary card with a value and optional change text. | Revenue or order totals. |
| `components.Chart(title, "line", data)` | Recharts line chart with tooltips. | Time series. |
| `components.Chart(title, "bar", data)` | Recharts bar chart with tooltips. | Category comparisons. |
| `components.Chart(title, "area", data)` | Recharts area chart with tooltips. | Trends. |

The dashboard renderer does not currently register a table component. Use the model list pages for tabular records.

## Custom plugin pages

Register a plugin implementing `admin.Plugin` to add server-driven pages and sidebar items. Plugin pages are built from `admin/components` values, not custom React bundles:

```go
type ReportsPlugin struct { core.BasePlugin }

func (*ReportsPlugin) ID() string { return "reports" }
func (*ReportsPlugin) Name() string { return "Reports" }
func (*ReportsPlugin) GetPages() map[string]components.Component {
    return map[string]components.Component{
        "overview": components.Page("Reports").WithChildren(components.Text("Sales overview")),
    }
}
func (*ReportsPlugin) GetMenuItems() []core.MenuItem {
    return []core.MenuItem{{Label: "Reports", Path: "/plugins/reports/pages/overview"}}
}

err := site.RegisterPlugin(ctx, &ReportsPlugin{})
```

The plugin provides menu items through `GetMenuItems`. Check `RegisterPlugin`'s error; duplicate IDs are rejected. Implement permission checks in the plugin's data operations.

## Site title and UI source

Set the site's title directly. `admin.UIConfig` controls the asset source and URL prefix. There is no `SiteConfig` with logo, favicon, or theme fields:

```go
site := admin.NewSite("commerce")
site.Title = "Acme Commerce"
ui := admin.DefaultUIConfig()
ui.Prefix = "/admin"
site.WithUIConfig(ui)
```

## Related guides

- [Admin overview](/docs/admin/overview/): architecture and security
- [Model configuration](/docs/admin/config/): list-view configuration
- [REST API overview](/docs/api/overview/): REST API framework

