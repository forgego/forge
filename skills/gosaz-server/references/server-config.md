# Server, Middleware & Configuration

## Default Middleware Installed by `server.NewServer`

1. `RequestIDMiddleware`
2. `ErrorHandler` (when `logger != nil`)
3. `log.Middleware` (when `logger != nil`)
4. `RequestSizeLimit` (when `server.max_request_size > 0`)
5. `SessionManager` (when `security.session_secret != ""`, `Cookie.Secure = true` in production)
6. `CSRF` (honors `security.csrf_trusted_origins` and `security.csrf_exempt_paths`)

Built-in endpoints:
- Health: `server.health_check_path` (`/health` by default) plus `/ready` and `/live` (register custom checks via `server.RegisterHealthCheck`).
- Metrics / Info / Profiling: opt-in via `server.metrics_enabled`, `server.info_endpoint`, and `server.enable_profiling` (when `app.debug: true`).

## Environment Overrides (`GOSAZ_*`)

Viper maps nested keys with underscores and `GOSAZ_` prefix:
- `GOSAZ_APP_ENV`, `GOSAZ_APP_DEBUG`
- `GOSAZ_SERVER_HOST`, `GOSAZ_SERVER_PORT`
- `GOSAZ_DATABASE_DRIVER`, `GOSAZ_DATABASE_HOST`, `GOSAZ_DATABASE_PORT`, `GOSAZ_DATABASE_USER`, `GOSAZ_DATABASE_PASSWORD`, `GOSAZ_DATABASE_NAME`
- `GOSAZ_SECURITY_SECRET_KEY`, `GOSAZ_SECURITY_SESSION_SECRET`
