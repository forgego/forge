package errors

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"
)

// CachedResponse represents a cached response for idempotency
type CachedResponse struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
	Timestamp  time.Time
}

// IdempotencyStore is the interface for idempotency key storage
type IdempotencyStore interface {
	Get(key string) (*CachedResponse, error)
	Set(key string, response *CachedResponse, ttl time.Duration) error
	Delete(key string) error
}

// IdempotencyKey extracts and validates idempotency keys
type IdempotencyKey struct {
	Key   string
	Valid bool
}

// ExtractIdempotencyKey extracts the idempotency key from a request
func ExtractIdempotencyKey(headerName, key string) *IdempotencyKey {
	if key == "" {
		return &IdempotencyKey{Valid: false}
	}

	// Validate key format (should be a valid string, not too long)
	if len(key) > 255 {
		return &IdempotencyKey{Valid: false}
	}

	// Hash the key for storage (optional, for security)
	hashedKey := hashKey(key)

	return &IdempotencyKey{
		Key:   hashedKey,
		Valid: true,
	}
}

// hashKey hashes an idempotency key
func hashKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}

// ValidateNestingDepth validates that nested idempotency keys don't exceed max depth
func ValidateNestingDepth(key string, currentDepth, maxDepth int) error {
	if currentDepth > maxDepth {
		return fmt.Errorf("idempotency key nesting depth exceeded: %d > %d", currentDepth, maxDepth)
	}
	return nil
}

type idempotencyRecorder struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (r *idempotencyRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *idempotencyRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// IdempotencyMiddleware caches and replays responses for state-changing requests
// that carry an idempotency key header.
func IdempotencyMiddleware(store IdempotencyStore, headerName string, ttl time.Duration, maxNestingDepth int) func(http.Handler) http.Handler {
	if store == nil {
		store = NewInMemoryStore()
	}
	if headerName == "" {
		headerName = "Idempotency-Key"
	}
	if ttl <= 0 {
		ttl = time.Hour
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				next.ServeHTTP(w, r)
				return
			}

			rawKey := r.Header.Get(headerName)
			if rawKey == "" {
				next.ServeHTTP(w, r)
				return
			}

			extracted := ExtractIdempotencyKey(headerName, rawKey)
			if !extracted.Valid {
				WriteError(w, r, NewProblem(
					ErrorTypeValidation,
					CodeValidationError,
					http.StatusBadRequest,
					"Invalid idempotency key",
					"The provided idempotency key is invalid or exceeds 255 characters",
				))
				return
			}

			if maxNestingDepth > 0 {
				if err := ValidateNestingDepth(rawKey, 0, maxNestingDepth); err != nil {
					WriteError(w, r, NewProblem(ErrorTypeValidation, CodeValidationError, http.StatusBadRequest, "Invalid idempotency key", err.Error()))
					return
				}
			}

			if cached, err := store.Get(extracted.Key); err == nil && cached != nil {
				for k, v := range cached.Headers {
					w.Header().Set(k, v)
				}
				status := cached.StatusCode
				if status == 0 {
					status = http.StatusOK
				}
				w.WriteHeader(status)
				_, _ = w.Write(cached.Body)
				return
			}

			rec := &idempotencyRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			if status < 500 {
				headers := make(map[string]string)
				for k, vals := range w.Header() {
					if len(vals) > 0 {
						headers[k] = vals[0]
					}
				}
				_ = store.Set(extracted.Key, &CachedResponse{
					StatusCode: status,
					Headers:    headers,
					Body:       append([]byte(nil), rec.body.Bytes()...),
					Timestamp:  time.Now(),
				}, ttl)
			}
		})
	}
}
