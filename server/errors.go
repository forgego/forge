package server

import (
	"strings"
	"time"

	"github.com/forgego/forge/api/errors"
	"github.com/forgego/forge/config"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/log"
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

func hasExplicitErrorSettings(s config.ErrorSettings) bool {
	return s.ProblemDetails.TypeBaseURL != "" ||
		s.ProblemDetails.IncludeStackTrace ||
		s.ProblemDetails.IncludeInternalDetails ||
		s.Sanitization.HideDatabaseErrors ||
		s.Sanitization.HideStackTraces ||
		s.Sanitization.RedactPII ||
		len(s.Sanitization.PIIPatterns) > 0 ||
		s.HTTP.IncludeLinkHeader ||
		s.HTTP.IncludeRetryAfter ||
		s.HTTP.ProblemJSONContentType
}

// ErrorHandlerOptionsFromSettings builds ErrorHandlerOptions from config.ErrorSettings.
func ErrorHandlerOptionsFromSettings(settings config.ErrorSettings, logger *log.Logger) *ErrorHandlerOptions {
	opts := DefaultErrorHandlerOptions()
	if logger != nil {
		opts.Logger = logger.Logger
	}
	if !hasExplicitErrorSettings(settings) {
		return opts
	}
	if settings.ProblemDetails.TypeBaseURL != "" {
		opts.HandlerConfig.TypeBaseURL = settings.ProblemDetails.TypeBaseURL
	}
	opts.HandlerConfig.IncludeLinkHeader = settings.HTTP.IncludeLinkHeader
	opts.HandlerConfig.IncludeRetryAfter = settings.HTTP.IncludeRetryAfter
	opts.HandlerConfig.ProblemJSONContentType = settings.HTTP.ProblemJSONContentType
	opts.HandlerConfig.IncludeStackTrace = settings.ProblemDetails.IncludeStackTrace
	opts.HandlerConfig.IncludeInternalDetails = settings.ProblemDetails.IncludeInternalDetails
	san := settings.Sanitization
	if san.HideStackTraces || san.HideDatabaseErrors || san.RedactPII || len(san.PIIPatterns) != 0 {
		opts.HandlerConfig.Sanitizer = errors.NewSanitizer(errors.SanitizerConfig{
			HideStackTraces:  san.HideStackTraces,
			HideDatabaseErrs: san.HideDatabaseErrors,
			RedactPII:        san.RedactPII,
			PIIPatterns:      san.PIIPatterns,
		})
	}
	return opts
}

// IdempotencyMiddlewareFromSettings builds idempotency middleware from config settings.
// Install it on individual routes or groups after authentication and authorization.
// Concurrent retries are coalesced within this middleware instance. For cookie-based
// authentication, isolate the store per principal. Returns nil when disabled.
func IdempotencyMiddlewareFromSettings(settings config.IdempotencySettings, database *db.DB) Middleware {
	if !settings.Enabled {
		return nil
	}
	var store errors.IdempotencyStore
	if strings.EqualFold(settings.StoreType, "database") && database != nil {
		if dbStore, err := errors.NewDatabaseStore(database, ""); err == nil {
			store = dbStore
		}
	}
	if store == nil {
		store = errors.NewInMemoryStore()
	}
	ttl := time.Duration(settings.CacheTTL) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	return errors.IdempotencyMiddleware(store, settings.HeaderName, ttl, settings.MaxNestingDepth)
}
