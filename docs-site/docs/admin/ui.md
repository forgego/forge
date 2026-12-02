---
sidebar_position: 5
description: UI architecture, dashboard layout, charts, custom plugin pages, and theming.
image: /social-card.png
---

# Admin UI, Dashboard & Custom Plugins

The Forge Admin frontend is a standalone React 19 Single Page Application ("Workbench") that communicates with your Go backend over a type-safe JSON API.

---

## Workbench Interface

### App Shell

- **Sidebar:** Displays pinned models, model groups with record counts, a live model filter, and navigation links to the Dashboard, Activity, Schema Explorer, and registered plugins.
- **Top bar:** Shows breadcrumbs, the command palette trigger, density toggle, light/dark/system theme toggle, theme customizer, and user menu.
- **Command palette:** Press `Ctrl+K` / `⌘+K` or `/` (outside text inputs) to search records across models, jump to pages or models, or run quick actions.

### Keyboard Shortcuts

| Shortcut | Scope | Action |
| :--- | :--- | :--- |
| `Ctrl+K` / `⌘+K` or `/` | Global | Open the command palette (on the list page, `/` focuses the list search input). |
| `j` / `k` | List page | Move row focus down / up. |
| `x` | List page | Toggle selection on the focused row. |
| `Enter` | List page | Open the record inspector for the focused row. |
| `Esc` | List page / Palette | Close the command palette or record inspector, or clear row selection. |
| `Ctrl+S` / `⌘+S` | Record page | Save changes on create or edit forms. |

### List Page

- **View tabs & filter chips:** Switch between saved views and inspect or clear active filters as chips above the table.
- **Record inspector:** Opening a row displays a slide-over record inspector synced to the `?open=<id>` URL query parameter.
- **Floating bulk bar:** Selecting one or more rows reveals a floating bottom action bar with selection count, Clear, configured bulk actions, and bulk delete (when permitted).

### Record Page

- **Section outline:** A side outline lists form sections, inline relations, JSON, and history with active-section tracking and change/error indicators.
- **Edited-field markers & sticky save bar:** Modified fields are highlighted in place, and a sticky save bar shows the unsaved change count with Discard/Cancel and Save (`Ctrl+S` / `⌘+S`).
- **JSON view & full history:** Existing records include a pretty-printed raw JSON section with one-click copy and an inline audit history section with a **View full history** dialog.

### Activity & Schema Explorer

- **Activity (`/activity`):** Lists audit log entries grouped by day with a model filter and pagination.
- **Schema Explorer (`/registry?model=<name>`):** Inspects registered models, showing fields, relations, static fieldsets, your permissions, configured actions, and model API endpoints.

### Density & Themes

- **Density toggle:** Switches between `comfortable` and `compact` layout density and persists the choice in `localStorage`.
- **Theme toggle & customizer:** Switches light/dark/system mode and lets users pick a primary color preset and border radius. The default preset is **Ember**.

---

## Dashboard Layout

By default, the Workbench dashboard shows KPI tiles (record counts for top models and total records), a recent activity panel, and a filterable models panel. To add Recharts analytics charts or custom summary cards, configure a server-driven dashboard with `core.SetDashboard` and `components.Chart` — configured SDUI layouts continue to render below the default panels. That layout is global; model-specific widget pinning and `Site.AddWidget` are not available.

```go
package main

import (
    "github.com/forgego/forge/admin/components"
    "github.com/forgego/forge/admin/core"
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

---

## Dashboard Components

| Component | Rendering | Common Use Case |
| :--- | :--- | :--- |
| `components.Stats(label, value, change)` | Summary card with a value and optional change text. | Revenue or order totals. |
| `components.Chart(title, "line", data)` | Recharts line chart with tooltips. | Time series. |
| `components.Chart(title, "bar", data)` | Recharts bar chart with tooltips. | Category comparisons. |
| `components.Chart(title, "area", data)` | Recharts area chart with tooltips. | Trends. |

The dashboard renderer does not currently register a table component. Use the model list pages for tabular records.

---

## Custom Plugin Pages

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

---

## Theming & Brand Customization

Set the site's title directly. `admin.UIConfig` controls the asset source and URL prefix. There is no `SiteConfig` with logo, favicon, or theme fields:

```go
site := admin.NewSite("commerce")
site.Title = "Acme Commerce"
ui := admin.DefaultUIConfig()
ui.Prefix = "/admin"
site.WithUIConfig(ui)
```

---

## Next Steps

- **[Admin Overview](/docs/admin/overview/)**: Architecture and security overview.
- **[Model Configuration](/docs/admin/config/)**: Detailed list view configuration.
- **[REST API Overview](/docs/api/overview/)**: Explore the REST API framework.

