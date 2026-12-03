package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

func TestDefaultMiddlewareReference_A239(t *testing.T) {
	srv, err := NewServer(config.NewConfig(), &config.Settings{}, nil, WithDatabase(storestest.OpenMemory(t)))
	if err != nil {
		t.Fatal(err)
	}
	srv.RegisterRoutes(func(r *Router) {
		r.Get("/deadline", func(w http.ResponseWriter, req *http.Request) {
			_, hasDeadline := req.Context().Deadline()
			if hasDeadline {
				t.Error("NewServer unexpectedly installed Timeout")
			}
		})
	})
	srv.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/deadline", nil))
}

func TestCSRFIsEnabledByDefault(t *testing.T) {
	srv := documentedServer(t, &config.Settings{})
	srv.RegisterRoutes(func(r *Router) {
		r.Post("/write", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})
	req := httptest.NewRequest(http.MethodPost, "https://example.com/write", nil)
	req.Header.Set("Origin", "https://other.example.com")
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestCSRFRejectsInvalidTrustedOriginAtStartup(t *testing.T) {
	settings := &config.Settings{Security: config.SecuritySettings{CSRFTrustedOrigins: []string{"https://example.com/path"}}}
	_, err := NewServer(config.NewConfig(), settings, nil)
	if err == nil || !strings.Contains(err.Error(), "security.csrf_trusted_origins") {
		t.Fatalf("NewServer error = %v, want invalid CSRF origin", err)
	}
}

func TestProductionSecretValidationReference_A257(t *testing.T) {
	valid := config.SecuritySettings{
		SecretKey:     "unique-production-app-secret-12345678",
		SessionSecret: "unique-production-session-secret-1234",
	}
	for _, tc := range []struct {
		name      string
		keys      config.SecuritySettings
		wantError bool
	}{
		{"distinct keys", valid, false},
		{"short app key", config.SecuritySettings{SecretKey: "short-value", SessionSecret: valid.SessionSecret}, true},
		{"short session key", config.SecuritySettings{SecretKey: valid.SecretKey, SessionSecret: "short-value"}, true},
		{"reused keys", config.SecuritySettings{SecretKey: valid.SecretKey, SessionSecret: valid.SecretKey}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{config: config.NewConfig(), settings: &config.Settings{
				App: config.AppSettings{Env: "production"}, Security: tc.keys,
			}}
			err := srv.validateProductionSecrets()
			if (err != nil) != tc.wantError {
				t.Fatalf("validation error = %v, want error = %t", err, tc.wantError)
			}
		})
	}
}

func TestOptionalResponseMiddlewareReference(t *testing.T) {
	cfg := config.NewConfig()
	cfg.Set("server.cors.enabled", true)
	cfg.Set("server.cors.allowed_origins", []string{"https://store.example.com"})
	srv, err := NewServer(cfg, &config.Settings{}, nil, WithDatabase(storestest.OpenMemory(t)))
	if err != nil {
		t.Fatal(err)
	}
	srv.RegisterRoutes(func(r *Router) {
		r.Get("/plain", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/plain", nil)
	req.Header.Set("Origin", "https://store.example.com")
	srv.Handler.ServeHTTP(rec, req)
	t.Run("CORS middleware is opt-in", func(t *testing.T) {
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("CORS installed by default: %q", got)
		}
	})
	t.Run("secure headers middleware is opt-in", func(t *testing.T) {
		if got := rec.Header().Get("X-Content-Type-Options"); got != "" {
			t.Fatalf("SecureHeaders installed by default: %q", got)
		}
	})
}
