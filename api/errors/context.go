package errors

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

// RequestIDHeader is the standard header name for request IDs
const RequestIDHeader = "X-Request-ID"

// RequestIDKey is the context key type for request ID
type requestIDKey struct{}
type requestIDOptionsKey struct{}
type requestIDOptions struct {
	header  string
	include bool
}

func requestIDPolicy(r *http.Request) requestIDOptions {
	if r != nil {
		if opts, ok := r.Context().Value(requestIDOptionsKey{}).(requestIDOptions); ok {
			return opts
		}
	}
	return requestIDOptions{RequestIDHeader, true}
}

// GetRequestIDFromContext extracts the request ID from context
func GetRequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// WithRequestID adds a request ID to the context
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, requestID)
}

// GetRequestIDFromRequest extracts the request ID from the request header or context
func GetRequestIDFromRequest(r *http.Request) string {
	// First check context
	if id := GetRequestIDFromContext(r.Context()); id != "" {
		return id
	}
	// Then check header
	return r.Header.Get(requestIDPolicy(r).header)
}

// RequestIDMiddleware creates middleware that generates and propagates request IDs
func RequestIDMiddleware(headerName string, generateIfMissing bool) func(http.Handler) http.Handler {
	return RequestIDMiddlewareWithOptions(headerName, generateIfMissing, true)
}

// RequestIDMiddlewareWithOptions creates middleware that extracts or generates
// request IDs and optionally writes them to the response header.
func RequestIDMiddlewareWithOptions(headerName string, generateIfMissing, includeInResponse bool) func(http.Handler) http.Handler {
	if headerName == "" {
		headerName = RequestIDHeader
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), requestIDOptionsKey{}, requestIDOptions{headerName, includeInResponse})
			requestID := r.Header.Get(headerName)

			if requestID == "" && generateIfMissing {
				requestID = uuid.New().String()
			}

			if requestID != "" {
				ctx = WithRequestID(ctx, requestID)

				if includeInResponse {
					w.Header().Set(headerName, requestID)
				}
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// DefaultRequestIDMiddleware creates the default request ID middleware
func DefaultRequestIDMiddleware() func(http.Handler) http.Handler {
	return RequestIDMiddleware(RequestIDHeader, true)
}
