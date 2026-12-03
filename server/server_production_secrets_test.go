package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/stores/storestest"
	"github.com/stretchr/testify/require"
)

const (
	testSecureSecretKey   = "test-production-secret-key-that-is-long-and-explicit-001"
	testSecureSessionKey  = "test-production-session-secret-long-and-explicit-003"
	testExplicitSecretKey = "explicit-config-secret-key-long-and-secure-value-001"
	testExplicitSessKey   = "explicit-config-session-secret-long-secure-value-003"
)

// withCleanSecretEnv guarantees NewConfig generates ephemeral secrets by
// removing any explicit secret configuration from the environment.
func withCleanSecretEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"GOSAZ_SECURITY_SECRET_KEY",
		"GOSAZ_SECURITY_SESSION_SECRET",
	}
	old := make(map[string]string, len(keys))
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			old[k] = v
		}
		require.NoError(t, os.Unsetenv(k))
	}
	t.Cleanup(func() {
		for _, k := range keys {
			_ = os.Unsetenv(k)
		}
		for k, v := range old {
			_ = os.Setenv(k, v)
		}
	})
}

func productionSettingsWith(security config.SecuritySettings) *config.Settings {
	return &config.Settings{
		App:      config.AppSettings{Env: "production"},
		Security: security,
	}
}

func secureTestSecurity() config.SecuritySettings {
	return config.SecuritySettings{
		SecretKey:     testSecureSecretKey,
		SessionSecret: testSecureSessionKey,
	}
}

// Production with explicit secure settings must start even when the Config
// holds generated ephemeral secrets.
func TestProductionWithExplicitSecureSettingsStarts(t *testing.T) {
	withCleanSecretEnv(t)
	cfg := config.NewConfig()
	require.NotEmpty(t, cfg.GeneratedSecrets(), "test requires a config with generated secrets")
	srv, err := NewServer(cfg, productionSettingsWith(secureTestSecurity()), nil, WithDatabase(storestest.OpenMemory(t)))
	require.NoError(t, err)
	require.NoError(t, srv.validateProductionSecrets())
}

// Production with empty effective security must fail, even when the Config
// itself holds explicit secrets (the server uses Settings, not Config).
func TestProductionWithEmptySettingsSecurityFails(t *testing.T) {
	t.Setenv("GOSAZ_SECURITY_SECRET_KEY", testExplicitSecretKey)
	t.Setenv("GOSAZ_SECURITY_SESSION_SECRET", testExplicitSessKey)
	cfg := config.NewConfig()
	require.Empty(t, cfg.GeneratedSecrets())
	_, err := NewServer(cfg, productionSettingsWith(config.SecuritySettings{}), nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "security.secret_key")
	require.Contains(t, err.Error(), "security.session_secret")
}

// Production with placeholder effective security must fail.
func TestProductionWithPlaceholderSettingsSecurityFails(t *testing.T) {
	t.Setenv("GOSAZ_SECURITY_SECRET_KEY", testExplicitSecretKey)
	t.Setenv("GOSAZ_SECURITY_SESSION_SECRET", testExplicitSessKey)
	cfg := config.NewConfig()
	require.Empty(t, cfg.GeneratedSecrets())
	_, err := NewServer(cfg, productionSettingsWith(config.SecuritySettings{
		SecretKey:     "change-me-in-production-please",
		SessionSecret: "secret",
	}), nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "security.secret_key")
}

// Non-production environments are unaffected by secret validation.
func TestNonProductionIgnoresInsecureSettingsSecurity(t *testing.T) {
	withCleanSecretEnv(t)
	cfg := config.NewConfig()
	for _, env := range []string{"development", "test", "staging", ""} {
		srv, err := NewServer(cfg, &config.Settings{
			App:      config.AppSettings{Env: env},
			Security: config.SecuritySettings{},
		}, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)
		require.NoError(t, srv.validateProductionSecrets(), "env %q should not be validated", env)
	}
}

// TestProductionEnvSecureCookiesIgnoreCase checks that every spelling of
// app.env that triggers production secret validation also marks cookies
// Secure, so " Production " cannot pass validation with plain-HTTP cookies.
func TestProductionEnvSecureCookiesIgnoreCase(t *testing.T) {
	for _, env := range []string{"production", "Production", " PRODUCTION "} {
		t.Run(env, func(t *testing.T) {
			settings := &config.Settings{
				App:      config.AppSettings{Env: env},
				Server:   config.ServerSettings{Host: "127.0.0.1", Port: "0", HealthCheckPath: "/health"},
				Security: secureTestSecurity(),
			}
			srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
			require.NoError(t, err)
			srv.RegisterRoutes(func(r *Router) {
				r.Post("/session", func(w http.ResponseWriter, r *http.Request) {
					srv.SessionManager().Put(r, "user", "alice")
					w.WriteHeader(http.StatusNoContent)
				})
			})

			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/session", nil))
			require.Equal(t, http.StatusNoContent, rec.Code)
			cookies := rec.Result().Cookies()
			require.Equal(t, 1, len(cookies), "expected only a session cookie")
			require.Equal(t, "gosaz_session", cookies[0].Name)
			require.True(t, cookies[0].Secure, "session cookie is not Secure for app.env %q", env)
		})
	}
}

// Regression for #290: app.debug=true is rejected in production the same way
// missing secrets are, and is still allowed outside production.
func TestProductionRejectsDebug(t *testing.T) {
	withCleanSecretEnv(t)
	cfg := config.NewConfig()

	settings := productionSettingsWith(secureTestSecurity())
	settings.App.Debug = true
	_, err := NewServer(cfg, settings, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "app.debug")

	settings.App.Debug = false
	srv, err := NewServer(cfg, settings, nil, WithDatabase(storestest.OpenMemory(t)))
	require.NoError(t, err)
	require.NoError(t, srv.validateProductionSecrets())

	dev := &config.Settings{App: config.AppSettings{Env: "development", Debug: true}}
	srv, err = NewServer(cfg, dev, nil, WithDatabase(storestest.OpenMemory(t)))
	require.NoError(t, err)
	require.NoError(t, srv.validateProductionSecrets())
}

// Both problems are reported together so an operator fixes them in one pass.
func TestProductionReportsSecretsAndDebugTogether(t *testing.T) {
	withCleanSecretEnv(t)
	settings := productionSettingsWith(config.SecuritySettings{})
	settings.App.Debug = true
	_, err := NewServer(config.NewConfig(), settings, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "security.secret_key")
	require.Contains(t, err.Error(), "app.debug")
}
