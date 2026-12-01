package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/forgego/forge/api/errors"
	"github.com/forgego/forge/api/exceptions"
	"github.com/forgego/forge/config"
	"github.com/forgego/forge/stores/storestest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer_AppliesErrorsRequestIDSettings(t *testing.T) {
	t.Run("custom header name and include_in_response false", func(t *testing.T) {
		settings := &config.Settings{}
		settings.Errors.RequestID = config.RequestIDSettings{
			HeaderName:        "X-Correlation-ID",
			GenerateIfMissing: true,
			IncludeInResponse: false,
		}
		srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)

		var seenInContext string
		srv.RegisterRoutes(func(r *Router) {
			r.Get("/ping", func(w http.ResponseWriter, req *http.Request) {
				seenInContext = errors.GetRequestIDFromContext(req.Context())
				errors.WriteError(w, req, fmt.Errorf("failure"))
			})
		})

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		rec := httptest.NewRecorder()
		srv.router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotEmpty(t, seenInContext, "request ID should still be generated in context")
		assert.Empty(t, rec.Header().Get("X-Correlation-ID"), "IncludeInResponse=false must omit response header")
		assert.Empty(t, rec.Header().Get("X-Request-ID"))
	})

	t.Run("generate_if_missing false leaves missing ID empty", func(t *testing.T) {
		settings := &config.Settings{}
		settings.Errors.RequestID = config.RequestIDSettings{
			HeaderName:        "X-Correlation-ID",
			GenerateIfMissing: false,
			IncludeInResponse: true,
		}
		srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)

		var seenInContext string
		srv.RegisterRoutes(func(r *Router) {
			r.Get("/ping", func(w http.ResponseWriter, req *http.Request) {
				seenInContext = errors.GetRequestIDFromContext(req.Context())
				w.WriteHeader(http.StatusOK)
			})
		})

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		rec := httptest.NewRecorder()
		srv.router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, seenInContext)
		assert.Empty(t, rec.Header().Get("X-Correlation-ID"))

		reqWithHeader := httptest.NewRequest(http.MethodGet, "/ping", nil)
		reqWithHeader.Header.Set("X-Correlation-ID", "trace-42")
		recWithHeader := httptest.NewRecorder()
		srv.router.ServeHTTP(recWithHeader, reqWithHeader)

		assert.Equal(t, "trace-42", seenInContext)
		assert.Equal(t, "trace-42", recWithHeader.Header().Get("X-Correlation-ID"))
	})
}

func TestNewServer_AppliesErrorsProblemDetailsAndSanitization(t *testing.T) {

	settings := &config.Settings{}
	settings.Errors.ProblemDetails = config.ProblemDetailsSettings{
		TypeBaseURL: "https://problems.example.org/v2",
	}
	settings.Errors.Sanitization = config.SanitizationSettings{
		HideDatabaseErrors: true,
		HideStackTraces:    true,
		RedactPII:          true,
		PIIPatterns:        []string{`account-[0-9]+`},
	}
	settings.Errors.HTTP = config.HTTPSettings{
		IncludeLinkHeader: false,
	}

	srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
	require.NoError(t, err)

	srv.RegisterRoutes(func(r *Router) {
		r.Get("/boom", func(w http.ResponseWriter, req *http.Request) {
			errors.WriteError(w, req, exceptions.NewAPIException(400, "invalid", "failed with account-9999", nil))
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	rec := httptest.NewRecorder()
	srv.router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, rec.Header().Get("Link"), "IncludeLinkHeader=false must omit Link header")

	var problem errors.Problem
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &problem))
	assert.True(t, strings.HasPrefix(problem.Type, "https://problems.example.org/v2/"), "got type %q", problem.Type)
	assert.Equal(t, "failed with [REDACTED]", problem.Detail)
}

func TestNewServer_AppliesErrorsIdempotencySettings(t *testing.T) {
	t.Run("enabled replays cached POST response", func(t *testing.T) {
		settings := &config.Settings{}
		settings.Errors.Idempotency = config.IdempotencySettings{
			Enabled:    true,
			HeaderName: "X-Idem-Key",
			CacheTTL:   60,
			StoreType:  "memory",
		}
		srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)

		var calls atomic.Int32
		srv.RegisterRoutes(func(r *Router) {
			r.With(IdempotencyMiddlewareFromSettings(settings.Errors.Idempotency, nil)).Post("/orders", func(w http.ResponseWriter, _ *http.Request) {
				n := calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = fmt.Fprintf(w, `{"order_number":%d}`, n)
			})
		})

		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodPost, "/orders", nil)
			req.Header.Set("X-Idem-Key", "req-abc-123")
			rec := httptest.NewRecorder()
			srv.router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusCreated, rec.Code)
			assert.Equal(t, `{"order_number":1}`, rec.Body.String())
		}
		assert.Equal(t, int32(1), calls.Load(), "handler must run only once for identical idempotency key")
	})

	t.Run("enabled without route middleware executes handler every time", func(t *testing.T) {
		settings := &config.Settings{}
		settings.Errors.Idempotency = config.IdempotencySettings{
			Enabled:    true,
			HeaderName: "X-Idem-Key",
		}
		srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)

		var calls atomic.Int32
		srv.RegisterRoutes(func(r *Router) {
			r.Post("/orders", func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusCreated)
			})
		})

		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodPost, "/orders", nil)
			req.Header.Set("X-Idem-Key", "req-abc-123")
			rec := httptest.NewRecorder()
			srv.router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusCreated, rec.Code)
		}
		assert.Equal(t, int32(2), calls.Load())
	})
}

func TestServerProblemTypeIsolation(t *testing.T) {
	var servers []*Server
	bases := []string{"https://one.test/problems", "https://two.test/problems"}
	for _, base := range bases {
		settings := &config.Settings{}
		settings.Errors.ProblemDetails.TypeBaseURL = base
		srv, err := NewServer(config.NewConfig(), settings, nil, WithDatabase(storestest.OpenMemory(t)))
		require.NoError(t, err)
		srv.router.Get("/problem", func(w http.ResponseWriter, r *http.Request) {
			errors.WriteError(w, r, exceptions.NewAPIException(400, "invalid", "invalid password", nil))
		})
		servers = append(servers, srv)
	}
	for i, srv := range servers {
		rec := httptest.NewRecorder()
		srv.router.ServeHTTP(rec, httptest.NewRequest("GET", "/problem", nil))
		var p errors.Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
		assert.Equal(t, bases[i]+"/bad-request-error", p.Type)
		assert.Equal(t, "invalid [REDACTED]", p.Detail)
	}
}

func TestConfiguredProblemResponseOptions(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		settings := config.ErrorSettings{}
		settings.ProblemDetails.TypeBaseURL = "https://errors.test"
		settings.ProblemDetails.IncludeInternalDetails = enabled
		settings.ProblemDetails.IncludeStackTrace = enabled
		settings.HTTP.IncludeRetryAfter = enabled
		settings.HTTP.ProblemJSONContentType = enabled
		handler := errors.NewHandler(ErrorHandlerOptionsFromSettings(settings, nil).HandlerConfig)
		write := func(err error) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			handler.HandleError(rec, httptest.NewRequest("GET", "/", nil), err)
			return rec
		}
		rec := write(exceptions.NewThrottled("slow down", 3*time.Second))
		if enabled {
			assert.Equal(t, "3", rec.Header().Get("Retry-After"))
			assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
		} else {
			assert.Empty(t, rec.Header().Get("Retry-After"))
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		}
		rec = write(fmt.Errorf("worker stopped"))
		var p errors.Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
		_, hasStack := p.Meta["stack_trace"]
		assert.Equal(t, enabled, hasStack)
		assert.Equal(t, enabled, p.Detail == "worker stopped")
	}
}

func TestRequestIDDefaultHeaderWithExplicitOptions(t *testing.T) {
	middleware := RequestIDMiddlewareFromSettings(config.RequestIDSettings{GenerateIfMissing: true})
	rec := httptest.NewRecorder()
	middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NotEmpty(t, errors.GetRequestIDFromContext(r.Context()))
		errors.WriteError(w, r, fmt.Errorf("failed"))
	})).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	require.Empty(t, rec.Header().Get(errors.RequestIDHeader))
}
