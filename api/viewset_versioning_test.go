package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/forgego/forge/api/permissions"
	"github.com/forgego/forge/api/versioning"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/orm"
	"github.com/forgego/forge/schema"
	forgehttp "github.com/forgego/forge/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type versionCapturePermission struct {
	captured *string
}

func (p versionCapturePermission) HasPermission(r *http.Request, _ permissions.ViewSet) bool {
	*p.captured = RequestVersion(r)
	return true
}

func (p versionCapturePermission) HasObjectPermission(_ *http.Request, _ permissions.ViewSet, _ interface{}) bool {
	return true
}

func (p versionCapturePermission) GetMessage() string {
	return "permission denied"
}

func (p versionCapturePermission) GetCode() string {
	return "permission_denied"
}

type failingVersionScheme struct{}

func (failingVersionScheme) DetermineVersion(*http.Request) (string, error) {
	return "", errors.New("unsupported version")
}

func (failingVersionScheme) Reverse(string, string, ...interface{}) string {
	return ""
}

type verTestItem struct {
	schema.BaseSchema
	ID   int64  `json:"id" db:"id"`
	Name string `json:"name" db:"name" validate:"required"`
}

func (verTestItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}

type verTestSerializer struct{ *BaseSerializer }

func newVerTestSerializer() Serializer {
	return &verTestSerializer{BaseSerializer: NewBaseSerializer(make(map[string]interface{}))}
}

func setupVersionedViewSet(t *testing.T, scheme versioning.Version, prefix string) (*forgehttp.Router, *string) {
	t.Helper()
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "ver.sqlite"), db.WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })

	_, err = database.Exec(`CREATE TABLE ver_items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL
	)`)
	require.NoError(t, err)

	manager, err := orm.NewManagerWithDB[verTestItem]("ver_items", database)
	require.NoError(t, err)
	require.NoError(t, manager.Create(t.Context(), &verTestItem{Name: "Item1"}))

	var captured string
	cfg := &ViewSetConfig{
		Model:       &verTestItem{},
		Queryset:    manager,
		Serializer:  newVerTestSerializer(),
		Versioning:  scheme,
		Permissions: []permissions.Permission{versionCapturePermission{captured: &captured}},
	}
	router := NewRouter(prefix)
	router.Register("items", cfg)
	handler := forgehttp.NewRouter()
	router.RegisterRoutes(handler)
	return handler, &captured
}

func TestBaseViewSet_VersioningStrategies(t *testing.T) {
	t.Run("header versioning", func(t *testing.T) {
		handler, captured := setupVersionedViewSet(t, versioning.NewHeaderVersioning(), "/api")
		req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
		req.Header.Set("Accept", "application/json; version=2.0")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "2.0", *captured)
	})

	t.Run("query param versioning", func(t *testing.T) {
		handler, captured := setupVersionedViewSet(t, versioning.NewQueryParameterVersioning(), "/api")
		req := httptest.NewRequest(http.MethodGet, "/api/items/?version=3", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "3", *captured)
	})

	t.Run("URL path versioning", func(t *testing.T) {
		handler, captured := setupVersionedViewSet(t, versioning.NewURLPathVersioning(), "/api/v1")
		req := httptest.NewRequest(http.MethodGet, "/api/v1/items/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "1", *captured)
	})

	t.Run("invalid version returns 404 problem response", func(t *testing.T) {
		handler, _ := setupVersionedViewSet(t, failingVersionScheme{}, "/api")
		req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json")
	})

	t.Run("unconfigured versioning leaves RequestVersion empty", func(t *testing.T) {
		handler, captured := setupVersionedViewSet(t, nil, "/api")
		*captured = "non-empty"
		req := httptest.NewRequest(http.MethodGet, "/api/items/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "", *captured)
	})
}
