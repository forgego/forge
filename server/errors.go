package server

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/log"
	"go.uber.org/zap"
)

// ErrorHandlerOptions configures error handling middleware
type ErrorHandlerOptions struct {
	// Logger for error logging
	Logger *zap.Logger
	// HandlerConfig configures the error handler
	HandlerConfig *errors.HandlerConfig
}

// DefaultErrorHandlerOptions returns default error handler options
func DefaultErrorHandlerOptions() *ErrorHandlerOptions {
	config := errors.DefaultHandlerConfig()
	return &ErrorHandlerOptions{
		Logger:        nil,
		HandlerConfig: config,
	}
}

// ErrorHandler creates middleware that handles errors and panics using the new error system
func ErrorHandler(opts *ErrorHandlerOptions) Middleware {
	if opts == nil {
		opts = DefaultErrorHandlerOptions()
	}

	// Create error handler
	if opts.HandlerConfig == nil {
		opts.HandlerConfig = errors.DefaultHandlerConfig()
	}

	// Set logger if provided
	if opts.Logger != nil {
		opts.HandlerConfig.Logger = opts.Logger
	}

	handler := errors.NewHandler(opts.HandlerConfig)

	return handler.Middleware()
}

// RequestIDMiddleware creates middleware for request ID handling
func RequestIDMiddleware() Middleware {
	return errors.DefaultRequestIDMiddleware()
}

// RequestIDMiddlewareFromSettings builds request ID middleware from config settings.
func RequestIDMiddlewareFromSettings(settings config.RequestIDSettings) Middleware {
	if settings == (config.RequestIDSettings{}) {
		return errors.DefaultRequestIDMiddleware()
	}
	if settings.HeaderName == "" {
		settings.HeaderName = errors.RequestIDHeader
	}
	return errors.RequestIDMiddlewareWithOptions(settings.HeaderName, settings.GenerateIfMissing, settings.IncludeInResponse)
}

// ErrorHandlerOptionsFromSettings builds ErrorHandlerOptions from config.ErrorSettings.
// A completely zero config.ErrorSettings uses DefaultErrorHandlerOptions(); otherwise
// every field is applied literally. Callers constructing partial Go structs should
// start from config.DefaultErrorSettings().
func ErrorHandlerOptionsFromSettings(settings config.ErrorSettings, logger *log.Logger) *ErrorHandlerOptions {
	opts := DefaultErrorHandlerOptions()
	if logger != nil {
		opts.Logger = logger.Logger
	}
	if !hasExplicitErrorSettings(settings) {
		return opts
	}
	opts.HandlerConfig.TypeBaseURL = settings.ProblemDetails.TypeBaseURL
	opts.HandlerConfig.IncludeLinkHeader = settings.HTTP.IncludeLinkHeader
	opts.HandlerConfig.IncludeRetryAfter = settings.HTTP.IncludeRetryAfter
	opts.HandlerConfig.ProblemJSONContentType = settings.HTTP.ProblemJSONContentType
	opts.HandlerConfig.IncludeStackTrace = settings.ProblemDetails.IncludeStackTrace
	opts.HandlerConfig.IncludeInternalDetails = settings.ProblemDetails.IncludeInternalDetails
	opts.HandlerConfig.Sanitizer = errors.NewSanitizer(errors.SanitizerConfig{
		HideStackTraces:  settings.Sanitization.HideStackTraces,
		HideDatabaseErrs: settings.Sanitization.HideDatabaseErrors,
		RedactPII:        settings.Sanitization.RedactPII,
		PIIPatterns:      settings.Sanitization.PIIPatterns,
	})
	return opts
}

func hasExplicitErrorSettings(settings config.ErrorSettings) bool {
	return !reflect.ValueOf(settings).IsZero()
}

// IdempotencyMiddlewareFromSettings builds idempotency middleware from config settings.
// Install it on individual routes or groups after authentication and authorization.
// Concurrent retries are coalesced within this middleware instance. For cookie-based
// authentication, isolate the store per principal. Returns a pass-through middleware
// when disabled.
func IdempotencyMiddlewareFromSettings(settings config.IdempotencySettings, database *db.DB) (Middleware, error) {
	if !settings.Enabled {
		return func(next http.Handler) http.Handler { return next }, nil
	}
	var store errors.IdempotencyStore
	switch strings.ToLower(strings.TrimSpace(settings.StoreType)) {
	case "", "memory":
		store = errors.NewInMemoryStore()
	case "database":
		if database == nil {
			return nil, fmt.Errorf("idempotency store_type %q requires a non-nil database", settings.StoreType)
		}
		dbStore, err := errors.NewDatabaseStore(database, "")
		if err != nil {
			return nil, fmt.Errorf("create database idempotency store: %w", err)
		}
		store = dbStore
	default:
		return nil, fmt.Errorf("unsupported idempotency store_type %q (valid values: \"\", \"memory\", \"database\")", settings.StoreType)
	}
	ttl := time.Duration(settings.CacheTTL) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	return errors.IdempotencyMiddleware(store, settings.HeaderName, ttl, settings.MaxNestingDepth), nil
}
