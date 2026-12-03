---
title: App Settings
description: Application-level settings (name, env, version, debug).
image: /social-card.png
---

# App Settings

`AppSettings` (`config/settings.go`) controls application identity and environment mode.

## Keys & Defaults

| Key | Env Override | Default | Description |
|---|---|---|---|
| `app.name` | `GOSAZ_APP_NAME` | `"forge"` | Application display name |
| `app.env` | `GOSAZ_APP_ENV` | `"development"` | Environment (`development`, `staging`, `production`) |
| `app.version` | `GOSAZ_APP_VERSION` | `"0.1.0"` | Application version string |
| `app.debug` | `GOSAZ_APP_DEBUG` | `false` | Enables debug behavior (e.g. profiling routes when `server.enable_profiling` is true) |

## Production Rules

When `app.env` is `production` (case-insensitive):
- `Server.Start` / `StartWithGracefulShutdown` refuses to listen if `app.debug` is `true`.
- Session cookies set `Secure: true`.
- The application and session secrets must be explicitly set, at least 32 bytes long, and distinct.

```yaml
app:
  name: store
  env: production
  version: 1.0.0
  debug: false
```
