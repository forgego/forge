---
title: Security Settings
description: Application and session secrets, CSRF trusted origins, and path exemptions.
image: /social-card.png
---

# Security Settings

`SecuritySettings` (`config/settings.go`) configures secrets and CSRF protection in `server.NewServer`.

## Keys & Defaults

| Key | Env Override | Default | Description |
|---|---|---|---|
| `security.secret_key` | `FORGE_SECURITY_SECRET_KEY` | `""` | Primary application secret |
| `security.session_secret` | `FORGE_SECURITY_SESSION_SECRET` | `""` | Enables `scs` session middleware when non-empty |
| `security.csrf_trusted_origins` | `FORGE_SECURITY_CSRF_TRUSTED_ORIGINS` | `nil` | Exact cross-origin browser origins allowed to send writes. Use a YAML list or a comma-separated environment value. |
| `security.csrf_exempt_paths` | `FORGE_SECURITY_CSRF_EXEMPT_PATHS` | `nil` | Paths and their descendants exempt from CSRF checks |

## Production Validation

When `app.env` is `production`, `Server.Start` / `StartWithGracefulShutdown` fails closed unless both `secret_key` and `session_secret` are:
1. Non-empty and not placeholder strings (such as `change-me`).
2. At least 32 bytes long.
3. Distinct from one another.

Generate independent secrets with:

```bash
openssl rand -hex 32
```
