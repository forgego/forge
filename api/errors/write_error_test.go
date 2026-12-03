package errors

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/api/exceptions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteErrorWritesProblems(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
	}{
		{"validation", exceptions.NewValidationError(nil), http.StatusBadRequest},
		{"authentication", exceptions.NewAuthenticationFailed("invalid"), http.StatusUnauthorized},
		{"permission", exceptions.NewPermissionDenied("forbidden"), http.StatusForbidden},
		{"not found", exceptions.NewNotFound("missing"), http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			WriteError(response, httptest.NewRequest(http.MethodGet, "/items", nil), tt.err)

			assert.Equal(t, tt.status, response.Code)
			assert.Equal(t, "application/problem+json", response.Header().Get("Content-Type"))
		})
	}
}

func TestWriteErrorSetsRetryAfter(t *testing.T) {
	response := httptest.NewRecorder()
	err := exceptions.NewThrottled("slow down", 5*time.Minute)

	WriteError(response, httptest.NewRequest(http.MethodGet, "/items", nil), err)

	assert.Equal(t, http.StatusTooManyRequests, response.Code)
	assert.Equal(t, "300", response.Header().Get("Retry-After"))
}

func TestWriteErrorHidesUnknownErrorMessage(t *testing.T) {
	response := httptest.NewRecorder()

	WriteError(response, httptest.NewRequest(http.MethodGet, "/items", nil), stderrors.New("database password exposed"))

	assert.Equal(t, http.StatusInternalServerError, response.Code)
	assert.NotContains(t, response.Body.String(), "database password exposed")
}

func TestHandlerIncludeInternalDetailsPreservesExplicitProblemAndCustomMapperDetail(t *testing.T) {
	t.Run("explicit Problem keeps its Detail", func(t *testing.T) {
		cfg := DefaultHandlerConfig()
		cfg.IncludeInternalDetails = true
		handler := NewHandler(cfg)

		explicit := NewProblem(ErrorTypeInternal, CodeInternalError, http.StatusInternalServerError, "Upstream Unavailable", "payment gateway timed out")
		rec := httptest.NewRecorder()
		handler.HandleError(rec, httptest.NewRequest(http.MethodGet, "/checkout", nil), explicit)

		var got Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "payment gateway timed out", got.Detail)
	})

	t.Run("CustomMapper internal Problem keeps its Detail", func(t *testing.T) {
		cfg := DefaultHandlerConfig()
		cfg.IncludeInternalDetails = true
		cfg.CustomMapper = func(err error, r *http.Request) *Problem {
			return NewProblem(ErrorTypeInternal, CodeInternalError, http.StatusInternalServerError, "Mapped Internal", "custom mapped detail")
		}
		handler := NewHandler(cfg)

		rec := httptest.NewRecorder()
		handler.HandleError(rec, httptest.NewRequest(http.MethodGet, "/checkout", nil), fmt.Errorf("raw internal error"))

		var got Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "custom mapped detail", got.Detail)
	})

	t.Run("plain error still gets sanitized internal detail", func(t *testing.T) {
		cfg := DefaultHandlerConfig()
		cfg.IncludeInternalDetails = true
		handler := NewHandler(cfg)

		rec := httptest.NewRecorder()
		handler.HandleError(rec, httptest.NewRequest(http.MethodGet, "/checkout", nil), stderrors.New("worker stopped"))

		var got Problem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.Equal(t, "worker stopped", got.Detail)
	})
}
