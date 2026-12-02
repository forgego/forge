package errors

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
)

// Problem implements RFC 7807 Problem Details for HTTP APIs
type Problem struct {
	generatedURI string // Original URI, so a handler can rebase framework types and preserve custom URIs.
	// Type is a URI reference that identifies the problem type
	Type string `json:"type" xml:"type"`
	// Title is a short, human-readable summary of the problem type
	Title string `json:"title" xml:"title"`
	// Status is the HTTP status code
	Status int `json:"status" xml:"status"`
	// Detail is a human-readable explanation specific to this occurrence
	Detail string `json:"detail,omitempty" xml:"detail,omitempty"`
	// Instance is a URI reference that identifies the specific occurrence
	Instance string `json:"instance,omitempty" xml:"instance,omitempty"`
	// Code is an application-level error code (extension to RFC 7807)
	Code string `json:"code,omitempty" xml:"code,omitempty"`
	// RequestID is the request identifier (correlation ID)
	RequestID string `json:"request_id,omitempty" xml:"request_id,omitempty"`
	// Meta contains additional metadata (extension to RFC 7807)
	Meta map[string]interface{} `json:"meta,omitempty" xml:"-"`
	// Errors contains field-level validation errors (extension for validation errors)
	Errors map[string][]FieldError `json:"errors,omitempty" xml:"-"`
}

// FieldError represents a field-level validation error
type FieldError struct {
	Message string `json:"message" xml:"message"`
	Code    string `json:"code,omitempty" xml:"code,omitempty"`
}

// NewProblem creates a new Problem Details structure
func NewProblem(errType ErrorType, code string, status int, title, detail string) *Problem {
	uri := getTypeURI(errType)
	return &Problem{
		generatedURI: uri,
		Type:         uri,
		Title:        title,
		Status:       status,
		Detail:       detail,
		Code:         code,
		Meta:         make(map[string]interface{}),
	}
}

func (p *Problem) forHandler(baseURL string) *Problem {
	result := *p
	result.Meta = maps.Clone(p.Meta)
	if baseURL != "" && p.generatedURI != "" && p.Type == p.generatedURI {
		result.Type = strings.TrimRight(baseURL, "/") + p.Type[strings.LastIndexByte(p.Type, '/'):]
	}
	return &result
}

// NewProblemFromError creates a Problem from a ProblemError
func NewProblemFromError(err ProblemError, instance string) *Problem {
	problem := err.ToProblem()
	if instance != "" {
		problem.Instance = instance
	}
	return problem
}

// WithInstance sets the instance URI
func (p *Problem) WithInstance(instance string) *Problem {
	p.Instance = instance
	return p
}

// WithRequestID sets the request/correlation ID
func (p *Problem) WithRequestID(requestID string) *Problem {
	p.RequestID = requestID
	return p
}

// WithMeta sets metadata
func (p *Problem) WithMeta(key string, value interface{}) *Problem {
	if p.Meta == nil {
		p.Meta = make(map[string]interface{})
	}
	p.Meta[key] = value
	return p
}

// WithMetaMap sets multiple metadata entries
func (p *Problem) WithMetaMap(meta map[string]interface{}) *Problem {
	if p.Meta == nil {
		p.Meta = make(map[string]interface{})
	}
	for k, v := range meta {
		p.Meta[k] = v
	}
	return p
}

// WithFieldError adds a field-level validation error
func (p *Problem) WithFieldError(field, message, code string) *Problem {
	if p.Errors == nil {
		p.Errors = make(map[string][]FieldError)
	}
	p.Errors[field] = append(p.Errors[field], FieldError{
		Message: message,
		Code:    code,
	})
	return p
}

// WithFieldErrors sets multiple field-level errors
func (p *Problem) WithFieldErrors(errors map[string][]FieldError) *Problem {
	if p.Errors == nil {
		p.Errors = make(map[string][]FieldError)
	}
	for field, fieldErrors := range errors {
		p.Errors[field] = append(p.Errors[field], fieldErrors...)
	}
	return p
}

// getTypeURI generates the type URI for the problem
func getTypeURI(errType ErrorType) string {
	baseURL := GetTypeBaseURL()
	return fmt.Sprintf("%s/%s", baseURL, string(errType))
}

// WriteJSON writes the problem as JSON to the HTTP response.
func (p *Problem) WriteJSON(w http.ResponseWriter) error {
	return p.write(w, nil, false, true)
}

// WriteXML writes the problem as XML to the HTTP response.
func (p *Problem) WriteXML(w http.ResponseWriter) error {
	return p.write(w, nil, true, true)
}

// Write writes the problem using the requested representation.
func (p *Problem) Write(w http.ResponseWriter, r *http.Request) error {
	return p.writeNegotiated(w, r, true)
}

func (p *Problem) writeNegotiated(w http.ResponseWriter, r *http.Request, problemJSON bool) error {
	return p.write(w, r, prefersProblemXML(r), problemJSON)
}

func prefersProblemXML(r *http.Request) bool {
	if r == nil {
		return false
	}
	accept := strings.Join(r.Header.Values("Accept"), ",")
	if strings.TrimSpace(accept) == "" {
		return false
	}
	wantXML := false
	for _, part := range strings.Split(accept, ",") {
		segments := strings.Split(part, ";")
		mt := strings.ToLower(strings.TrimSpace(segments[0]))
		if mt == "" || isZeroQuality(segments[1:]) {
			continue
		}
		switch mt {
		case "application/json", "application/problem+json", "*/*", "application/*":
			return false
		case "application/xml", "text/xml", "application/problem+xml":
			wantXML = true
		}
	}
	return wantXML
}

func isZeroQuality(params []string) bool {
	for _, param := range params {
		k, v, ok := strings.Cut(param, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && q == 0 {
			return true
		}
	}
	return false
}

func (p *Problem) write(w http.ResponseWriter, r *http.Request, asXML, problemJSON bool) error {
	opts := requestIDPolicy(r)
	if p.RequestID == "" {
		id := w.Header().Get(opts.header)
		if r != nil {
			if reqID := GetRequestIDFromRequest(r); reqID != "" {
				id = reqID
			}
		}
		if id != "" {
			p.WithRequestID(id).WithMeta("request_id", id)
		}
	}
	if opts.include && p.RequestID != "" && w.Header().Get(opts.header) == "" {
		w.Header().Set(opts.header, p.RequestID)
	}
	if asXML {
		w.Header().Set("Content-Type", "application/problem+xml")
		w.WriteHeader(p.Status)
		if _, err := w.Write([]byte(xml.Header)); err != nil {
			return err
		}
		return xml.NewEncoder(w).Encode(p)
	}
	contentType := "application/json"
	if problemJSON {
		contentType = "application/problem+json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(p.Status)
	return json.NewEncoder(w).Encode(p)
}

// MarshalJSON implements json.Marshaler
func (p *Problem) MarshalJSON() ([]byte, error) {
	type Alias Problem
	return json.Marshal(&struct {
		*Alias
	}{
		Alias: (*Alias)(p),
	})
}

// String returns a string representation of the problem
func (p *Problem) String() string {
	if p.Detail != "" {
		return fmt.Sprintf("%s: %s", p.Title, p.Detail)
	}
	return p.Title
}

// Error implements the error interface
func (p *Problem) Error() string {
	return p.String()
}
