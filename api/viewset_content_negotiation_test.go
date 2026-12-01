package api

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/forgego/forge/api/parsers"
	"github.com/forgego/forge/api/renderers"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/orm"
	"github.com/forgego/forge/schema"
	forgehttp "github.com/forgego/forge/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cnTestItem struct {
	schema.BaseSchema
	ID     int64  `json:"id" db:"id"`
	Name   string `json:"name" db:"name" validate:"required"`
	Count  int64  `json:"count" db:"count"`
	Active bool   `json:"active" db:"active"`
}

func (cnTestItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.Int64Field("count"),
		schema.BoolField("active"),
	}
}

type cnTestSerializer struct{ *BaseSerializer }

func newCNTestSerializer() Serializer {
	return &cnTestSerializer{BaseSerializer: NewBaseSerializer(make(map[string]interface{}))}
}

func setupCNViewSet(t *testing.T, perPage int) (*orm.Manager[cnTestItem], *forgehttp.Router) {
	t.Helper()
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "cn.sqlite"), db.WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })

	_, err = database.Exec(`CREATE TABLE cn_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		count INTEGER NOT NULL DEFAULT 0,
		active INTEGER NOT NULL DEFAULT 0
	)`)
	require.NoError(t, err)

	manager, err := orm.NewManagerWithDB[cnTestItem]("cn_items", database)
	require.NoError(t, err)

	cfg := &ViewSetConfig{
		Model:      &cnTestItem{},
		Queryset:   manager,
		Serializer: newCNTestSerializer(),
		PerPage:    perPage,
		Parsers: []parsers.Parser{
			parsers.NewJSONParser(),
			parsers.NewFormParser(),
			parsers.NewMultiPartParser(),
		},
		Renderers: []renderers.Renderer{
			renderers.NewJSONRenderer(),
			renderers.NewXMLRenderer(),
			renderers.NewCSVRenderer(),
			renderers.NewYAMLRenderer(),
		},
	}
	router := NewRouter("/api")
	router.Register("items", cfg)
	handler := forgehttp.NewRouter()
	router.RegisterRoutes(handler)
	return manager, handler
}

func TestBaseViewSet_RequestParsersAndUnsupportedMediaType(t *testing.T) {
	_, handler := setupCNViewSet(t, 0)

	t.Run("form-urlencoded creates record with int and bool coercion", func(t *testing.T) {
		form := url.Values{}
		form.Set("name", "Widget")
		form.Set("count", "5")
		form.Set("active", "true")

		req := httptest.NewRequest(http.MethodPost, "/api/items/", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "Widget", body["name"])
		assert.Equal(t, float64(5), body["count"])
		assert.Equal(t, true, body["active"])
	})

	t.Run("multipart/form-data creates record", func(t *testing.T) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		require.NoError(t, mw.WriteField("name", "Gadget"))
		require.NoError(t, mw.WriteField("count", "12"))
		require.NoError(t, mw.WriteField("active", "false"))
		require.NoError(t, mw.Close())

		req := httptest.NewRequest(http.MethodPost, "/api/items/", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "Gadget", body["name"])
		assert.Equal(t, float64(12), body["count"])
		assert.Equal(t, false, body["active"])
	})

	t.Run("unsupported Content-Type returns 415 problem response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/items/", strings.NewReader("plain text"))
		req.Header.Set("Content-Type", "text/plain")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json")
	})
}

func TestBaseViewSet_ResponseRenderersAndNotAcceptable(t *testing.T) {
	manager, handler := setupCNViewSet(t, 0)
	require.NoError(t, manager.Create(t.Context(), &cnTestItem{Name: "Alpha", Count: 3, Active: true}))
	require.NoError(t, manager.Create(t.Context(), &cnTestItem{Name: "Beta", Count: 7, Active: false}))

	t.Run("Accept application/xml on list and retrieve", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
		req.Header.Set("Accept", "application/xml")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "application/xml", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Body.String(), "<name>Alpha</name>")
		var doc interface{}
		require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &doc))

		reqDetail := httptest.NewRequest(http.MethodGet, "/api/items/1", nil)
		reqDetail.Header.Set("Accept", "application/xml")
		recDetail := httptest.NewRecorder()
		handler.ServeHTTP(recDetail, reqDetail)
		require.Equal(t, http.StatusOK, recDetail.Code, recDetail.Body.String())
		assert.Equal(t, "application/xml", recDetail.Header().Get("Content-Type"))
		assert.Contains(t, recDetail.Body.String(), "<name>Alpha</name>")
	})

	t.Run("Accept text/csv and ?format=csv render rows", func(t *testing.T) {
		for _, tc := range []struct {
			url    string
			accept string
		}{
			{url: "/api/items/", accept: "text/csv"},
			{url: "/api/items/?format=csv", accept: "application/json"},
		} {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			req.Header.Set("Accept", tc.accept)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "text/csv", rec.Header().Get("Content-Type"))
			assert.Contains(t, rec.Body.String(), "Alpha")
			assert.Contains(t, rec.Body.String(), "Beta")
		}
	})

	t.Run("Accept application/x-yaml renders YAML", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/items/1", nil)
		req.Header.Set("Accept", "application/x-yaml")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "application/x-yaml", rec.Header().Get("Content-Type"))
		assert.Contains(t, rec.Body.String(), "name: Alpha")
	})

	t.Run("Accept image/png returns 406 problem response", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
		req.Header.Set("Accept", "image/png")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotAcceptable, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json")
	})

	t.Run("Accept */* and empty Accept default to JSON", func(t *testing.T) {
		for _, accept := range []string{"", "*/*"} {
			req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
			if accept != "" {
				req.Header.Set("Accept", accept)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
		}
	})
}

func TestViewSetConfig_PerPage(t *testing.T) {
	manager, handler := setupCNViewSet(t, 2)
	for _, name := range []string{"One", "Two", "Three", "Four"} {
		require.NoError(t, manager.Create(t.Context(), &cnTestItem{Name: name}))
	}

	req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Count   int                      `json:"count"`
		Next    *string                  `json:"next"`
		Results []map[string]interface{} `json:"results"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, 4, body.Count)
	assert.Len(t, body.Results, 2)
	assert.NotNil(t, body.Next)
}
