package api

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/gosaz/api/parsers"
	"github.com/gosaz-dev/gosaz/api/renderers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRenderer struct {
	mediaType string
	format    string
}

func (s stubRenderer) Render(interface{}) ([]byte, error)          { return nil, nil }
func (s stubRenderer) MediaType() string                           { return s.mediaType }
func (s stubRenderer) Format() string                              { return s.format }
func (s stubRenderer) RenderToWriter(io.Writer, interface{}) error { return nil }

func TestContentNegotiator_SelectRenderer_JSON(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Accept", "application/json")

	renderer := negotiator.SelectRenderer(req)
	require.NotNil(t, renderer)
	assert.Equal(t, "application/json", renderer.MediaType())
}

func TestContentNegotiator_SelectRenderer_CSV(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Accept", "text/csv")

	renderer := negotiator.SelectRenderer(req)
	require.NotNil(t, renderer)
	assert.Equal(t, "text/csv", renderer.MediaType())
}

func TestContentNegotiator_SelectRenderer_Default(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	req := httptest.NewRequest("GET", "/test", nil)
	// No Accept header

	renderer := negotiator.SelectRenderer(req)
	require.NotNil(t, renderer)
	// Should default to first renderer (JSON)
	assert.Equal(t, "application/json", renderer.MediaType())
}

func TestContentNegotiator_SelectParser_JSON(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
		},
	)

	req := httptest.NewRequest("POST", "/test", nil)
	req.Header.Set("Content-Type", "application/json")

	parser := negotiator.SelectParser(req)
	require.NotNil(t, parser)
	assert.Equal(t, "application/json", parser.MediaType())
}

func TestContentNegotiator_SelectParser_Form(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
		},
	)

	req := httptest.NewRequest("POST", "/test", nil)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	parser := negotiator.SelectParser(req)
	require.NotNil(t, parser)
	assert.Equal(t, "application/x-www-form-urlencoded", parser.MediaType())
}

func TestContentNegotiator_SelectParser_Default(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
		},
	)

	req := httptest.NewRequest("POST", "/test", nil)
	// No Content-Type header

	parser := negotiator.SelectParser(req)
	require.NotNil(t, parser)
	// Should default to first parser (JSON)
	assert.Equal(t, "application/json", parser.MediaType())
}

func TestContentNegotiator_SelectParser_WithCharset(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	req := httptest.NewRequest("POST", "/test", nil)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	parser := negotiator.SelectParser(req)
	require.NotNil(t, parser)
	assert.Equal(t, "application/json", parser.MediaType())
}

// Note: parseAcceptHeader is an internal function, testing through SelectRenderer
func TestContentNegotiator_ParseAcceptHeader(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	// Test single media type
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Accept", "application/json")
	renderer := negotiator.SelectRenderer(req)
	assert.NotNil(t, renderer)
	assert.Equal(t, "application/json", renderer.MediaType())

	// Test multiple media types
	req2 := httptest.NewRequest("GET", "/test", nil)
	req2.Header.Set("Accept", "application/json, text/csv")
	renderer2 := negotiator.SelectRenderer(req2)
	assert.NotNil(t, renderer2)
	assert.Equal(t, "application/json", renderer2.MediaType()) // First match
}

func TestContentNegotiator_QValuesAndFormatQuery(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewHTMLRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
		},
	)

	t.Run("q-values prefer higher quality", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0.4, text/html;q=0.9")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/html", renderer.MediaType())
	})

	t.Run("wildcard */* falls back to first renderer", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "*/*")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/json", renderer.MediaType())
	})

	t.Run("q=0 excludes media type", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0")
		renderer := negotiator.SelectRenderer(req)
		assert.Nil(t, renderer)
	})

	t.Run("format query overrides Accept header", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test?format=csv", nil)
		req.Header.Set("Accept", "application/json")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/csv", renderer.MediaType())
	})

	t.Run("unknown format query returns nil", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test?format=unknown", nil)
		renderer := negotiator.SelectRenderer(req)
		assert.Nil(t, renderer)
	})

	t.Run("q=0 excludes exact match even when */* is present", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0, */*")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/html", renderer.MediaType())
	})

	t.Run("q=0 excludes exact match even when type/* is present", func(t *testing.T) {
		cn := NewContentNegotiator(
			[]renderers.Renderer{
				renderers.NewJSONRenderer(),
				stubRenderer{mediaType: "application/vnd.api+json", format: "vnd"},
			},
			nil,
		)
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0, application/*;q=0.9")
		renderer := cn.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/vnd.api+json", renderer.MediaType())
	})

	t.Run("more specific range overrides type/* q=0 exclusion", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "text/*;q=0, text/html;q=0.6")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/html", renderer.MediaType())
	})

	t.Run("type/* q=0 excludes all matching subtypes without explicit override", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "*/*;q=0")
		assert.Nil(t, negotiator.SelectRenderer(req))
	})

	t.Run("each renderer uses its most specific match before comparing q-values", func(t *testing.T) {
		cn := NewContentNegotiator(
			[]renderers.Renderer{
				renderers.NewJSONRenderer(),
				stubRenderer{mediaType: "application/vnd.api+json", format: "vnd"},
			},
			nil,
		)
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0.2, application/*;q=0.9")
		renderer := cn.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/vnd.api+json", renderer.MediaType())
	})

	t.Run("tie-break on q prefers higher specificity then registration order", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "*/*, text/csv")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/csv", renderer.MediaType())

		reqTie := httptest.NewRequest("GET", "/test", nil)
		reqTie.Header.Set("Accept", "text/csv, text/html")
		rendererTie := negotiator.SelectRenderer(reqTie)
		require.NotNil(t, rendererTie)
		assert.Equal(t, "text/html", rendererTie.MediaType())
	})

	t.Run("duplicate matching specificity picks highest q", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=0.3, application/json;q=0.8, text/html;q=0.5")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/json", renderer.MediaType())
	})

	t.Run("invalid q values NaN Inf and out-of-range are rejected", func(t *testing.T) {
		for _, accept := range []string{
			"application/json;q=NaN",
			"application/json;q=nan",
			"application/json;q=Inf",
			"application/json;q=+Inf",
			"application/json;q=-Inf",
			"application/json;q=-0.1",
			"application/json;q=1.1",
		} {
			req := httptest.NewRequest("GET", "/test", nil)
			req.Header.Set("Accept", accept)
			assert.Nil(t, negotiator.SelectRenderer(req), "Accept=%q", accept)
		}

		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Set("Accept", "application/json;q=NaN, text/html;q=0.5")
		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/html", renderer.MediaType())
	})
}

func TestContentNegotiator_MultipleAcceptHeaderLines(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewCSVRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
		},
	)

	t.Run("matches renderer from second Accept header line", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Add("Accept", "text/xml")
		req.Header.Add("Accept", "application/json")

		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/json", renderer.MediaType())
	})

	t.Run("compares q-values across multiple Accept header lines", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Add("Accept", "application/json;q=0.3")
		req.Header.Add("Accept", "text/csv;q=0.8")

		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "text/csv", renderer.MediaType())
	})

	t.Run("multiple empty Accept lines fall back to first renderer", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/test", nil)
		req.Header.Add("Accept", "")
		req.Header.Add("Accept", "   ")

		renderer := negotiator.SelectRenderer(req)
		require.NotNil(t, renderer)
		assert.Equal(t, "application/json", renderer.MediaType())
	})
}

func TestContentNegotiator_SelectParser_MultipleContentTypeHeaders(t *testing.T) {
	negotiator := NewContentNegotiator(
		[]renderers.Renderer{
			renderers.NewJSONRenderer(),
		},
		[]parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
		},
	)

	t.Run("skips leading empty Content-Type line", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/test", nil)
		req.Header.Add("Content-Type", "")
		req.Header.Add("Content-Type", "application/x-www-form-urlencoded")

		parser := negotiator.SelectParser(req)
		require.NotNil(t, parser)
		assert.Equal(t, "application/x-www-form-urlencoded", parser.MediaType())
	})

	t.Run("rejects conflicting Content-Type header lines", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/test", nil)
		req.Header.Add("Content-Type", "application/json; charset=utf-8")
		req.Header.Add("Content-Type", "text/plain")

		parser := negotiator.SelectParser(req)
		assert.Nil(t, parser)
	})
}
