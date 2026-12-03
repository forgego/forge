package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubHistoryStore struct {
	entries []core.LogEntry
	err     error
}

func (s *stubHistoryStore) LogAction(_ context.Context, entry core.LogEntry) error {
	s.entries = append(s.entries, entry)
	return nil
}

func (s *stubHistoryStore) GetHistory(_ context.Context, modelName string, objectID string) ([]core.LogEntry, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []core.LogEntry
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if modelName != "" && !strings.EqualFold(e.ModelName, modelName) {
			continue
		}
		if objectID != "" && e.ObjectID != objectID {
			continue
		}
		out = append(out, e)
	}
	if out == nil {
		return []core.LogEntry{}, nil
	}
	return out, nil
}

type activityPrivateAdmin struct {
	mockAdmin
}

func (a *activityPrivateAdmin) ModelType() reflect.Type {
	return reflect.TypeOf(privateResponseModel{})
}

func newAuthenticatedActivityRouter(t *testing.T, registry *core.Registry, hm core.HistoryManager) (http.Handler, string) {
	t.Helper()
	router := NewRouter(registry)
	tokens := newAdminSessionStore()
	token, err := tokens.IssueToken(context.Background(), "staffuser", time.Hour)
	require.NoError(t, err)
	router.SetStores(Stores{Tokens: tokens})
	router.SetUserRepository(&stubAdminUserStore{
		users: map[string]*models.User{
			"staffuser": {ID: 1, Username: "staffuser", IsStaff: true, IsSuperuser: true, IsActive: true},
		},
	})
	if hm != nil {
		router.SetHistory(hm)
	}
	r := chi.NewRouter()
	router.RegisterRoutes(r)
	return r, token
}

type stubAdminUserStore struct {
	users map[string]*models.User
}

func (s *stubAdminUserStore) GetByUsername(_ context.Context, username string) (*models.User, error) {
	if u, ok := s.users[username]; ok {
		return u, nil
	}
	return nil, nil
}

func TestHandleActivity_NoHistoryManagerReturnsEmpty200(t *testing.T) {
	handler, token := newAuthenticatedActivityRouter(t, core.NewRegistry(), nil)

	req := httptest.NewRequest(http.MethodGet, "/api/activity", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var payload ActivityResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Empty(t, payload.Results)
	assert.Equal(t, 0, payload.Count)
	assert.Equal(t, 50, payload.Limit)
	assert.Equal(t, 0, payload.Offset)
}

func TestHandleActivity_RequiresAuthentication(t *testing.T) {
	handler, _ := newAuthenticatedActivityRouter(t, core.NewRegistry(), &stubHistoryStore{})

	req := httptest.NewRequest(http.MethodGet, "/api/activity", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestHandleActivity_FiltersPermissionsAndHiddenFieldsIdenticallyToHandleHistory(t *testing.T) {
	registry := core.NewRegistry()

	allowed := &activityPrivateAdmin{
		mockAdmin: mockAdmin{
			modelName:     "items",
			moduleAllowed: true,
			historyEntries: []core.LogEntry{
				{
					ID:          2,
					ModelName:   "items",
					ObjectID:    "10",
					Action:      core.ActionChange,
					ChangeStats: `{"name":{"old":"a","new":"b"},"private_value":{"old":"s1","new":"s2"},"credential":{"old":"c1","new":"c2"}}`,
				},
				{
					ID:          1,
					ModelName:   "items",
					ObjectID:    "10",
					Action:      core.ActionAdd,
					ChangeStats: `{"name":"a","private_value":"legacy-secret"}`,
				},
			},
			getObjectResponse: &privateResponseModel{ID: 10, Name: "a"},
		},
	}
	noModule := &mockAdmin{modelName: "secret_module", moduleAllowed: false}
	noView := &mockAdmin{modelName: "no_view", moduleAllowed: true, denyView: true}

	require.NoError(t, registry.Register(allowed))
	require.NoError(t, registry.Register(noModule))
	require.NoError(t, registry.Register(noView))

	history := &stubHistoryStore{
		entries: []core.LogEntry{
			{
				ID:          1,
				Timestamp:   time.Now().Add(-3 * time.Minute),
				ModelName:   "items",
				ObjectID:    "10",
				Action:      core.ActionAdd,
				ChangeStats: `{"name":"a","private_value":"legacy-secret"}`,
			},
			{
				ID:          2,
				Timestamp:   time.Now().Add(-2 * time.Minute),
				ModelName:   "secret_module",
				ObjectID:    "1",
				Action:      core.ActionAdd,
				ChangeStats: `{"secret":"module-denied"}`,
			},
			{
				ID:          3,
				Timestamp:   time.Now().Add(-1 * time.Minute),
				ModelName:   "no_view",
				ObjectID:    "2",
				Action:      core.ActionAdd,
				ChangeStats: `{"secret":"view-denied"}`,
			},
			{
				ID:          4,
				Timestamp:   time.Now(),
				ModelName:   "items",
				ObjectID:    "10",
				Action:      core.ActionChange,
				ChangeStats: `{"name":{"old":"a","new":"b"},"private_value":{"old":"s1","new":"s2"},"credential":{"old":"c1","new":"c2"}}`,
			},
		},
	}

	handler, token := newAuthenticatedActivityRouter(t, registry, history)

	req := httptest.NewRequest(http.MethodGet, "/api/activity", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "s1")
	assert.NotContains(t, body, "s2")
	assert.NotContains(t, body, "c1")
	assert.NotContains(t, body, "c2")
	assert.NotContains(t, body, "legacy-secret")
	assert.NotContains(t, body, "private_value")
	assert.NotContains(t, body, "credential")
	assert.NotContains(t, body, "module-denied")
	assert.NotContains(t, body, "view-denied")

	var act ActivityResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &act))
	require.Equal(t, 2, act.Count)
	require.Len(t, act.Results, 2)
	// Newest first
	assert.Equal(t, int64(4), act.Results[0].ID)
	assert.Equal(t, int64(1), act.Results[1].ID)

	// Compare filtered change_stats with per-record handleHistory output
	histReq := httptest.NewRequest(http.MethodGet, "/api/items/10/history", nil)
	histReq.Header.Set("Authorization", "Bearer "+token)
	histRec := httptest.NewRecorder()
	handler.ServeHTTP(histRec, histReq)
	require.Equal(t, http.StatusOK, histRec.Code, histRec.Body.String())

	var histPayload struct {
		Entries []core.LogEntry `json:"entries"`
	}
	require.NoError(t, json.Unmarshal(histRec.Body.Bytes(), &histPayload))
	require.Len(t, histPayload.Entries, 2)
	assert.Equal(t, histPayload.Entries[0].ChangeStats, act.Results[0].ChangeStats)
	assert.Equal(t, histPayload.Entries[1].ChangeStats, act.Results[1].ChangeStats)
}

func TestHandleActivity_PaginationModelFilterAndInvalidParams(t *testing.T) {
	registry := core.NewRegistry()
	require.NoError(t, registry.Register(&mockAdmin{modelName: "orders", moduleAllowed: true}))
	require.NoError(t, registry.Register(&mockAdmin{modelName: "users", moduleAllowed: true}))

	history := &stubHistoryStore{
		entries: []core.LogEntry{
			{ID: 1, ModelName: "orders", ObjectID: "1", Action: core.ActionAdd},
			{ID: 2, ModelName: "users", ObjectID: "1", Action: core.ActionAdd},
			{ID: 3, ModelName: "orders", ObjectID: "2", Action: core.ActionChange},
			{ID: 4, ModelName: "orders", ObjectID: "3", Action: core.ActionDelete},
		},
	}

	handler, token := newAuthenticatedActivityRouter(t, registry, history)

	// Filter by model + limit + offset
	req := httptest.NewRequest(http.MethodGet, "/api/activity?model=orders&limit=2&offset=1", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var act ActivityResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &act))
	assert.Equal(t, 3, act.Count)
	assert.Equal(t, 2, act.Limit)
	assert.Equal(t, 1, act.Offset)
	require.Len(t, act.Results, 2)
	// Orders newest first: 4, 3, 1 -> offset 1, limit 2 => 3, 1
	assert.Equal(t, int64(3), act.Results[0].ID)
	assert.Equal(t, int64(1), act.Results[1].ID)

	// Invalid limits & offsets -> 400 with respondError shape
	for _, path := range []string{
		"/api/activity?limit=0",
		"/api/activity?limit=-5",
		"/api/activity?limit=201",
		"/api/activity?limit=abc",
		"/api/activity?offset=-1",
		"/api/activity?offset=xyz",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code, "path=%s body=%s", path, rec.Body.String())
		var errPayload core.ErrorResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &errPayload))
		assert.NotEmpty(t, errPayload.Error.Code, "path=%s", path)
		assert.NotEmpty(t, errPayload.Error.Message, "path=%s", path)
	}
}

type objectScopedActivityAdmin struct {
	mockAdmin
	objects   map[string]any
	deniedIDs map[string]bool
}

func (a *objectScopedActivityAdmin) GetObject(_ context.Context, id any) (any, error) {
	key := fmt.Sprint(id)
	if obj, ok := a.objects[key]; ok {
		return obj, nil
	}
	return nil, fmt.Errorf("object %s not found", key)
}

func (a *objectScopedActivityAdmin) HasViewPermission(_ context.Context, _ any, obj any) bool {
	if obj == nil {
		return true
	}
	row, ok := obj.(map[string]any)
	if !ok {
		return false
	}
	return !a.deniedIDs[fmt.Sprint(row["id"])]
}

func TestHandleActivity_EnforcesObjectViewPermission(t *testing.T) {
	registry := core.NewRegistry()
	scoped := &objectScopedActivityAdmin{
		mockAdmin: mockAdmin{modelName: "items", moduleAllowed: true},
		objects: map[string]any{
			"1": map[string]any{"id": int64(1), "name": "Public Item"},
			"2": map[string]any{"id": int64(2), "name": "Restricted Item"},
		},
		deniedIDs: map[string]bool{"2": true},
	}
	require.NoError(t, registry.Register(scoped))

	history := &stubHistoryStore{
		entries: []core.LogEntry{
			{
				ID:          1,
				Timestamp:   time.Now().Add(-3 * time.Minute),
				ModelName:   "items",
				ObjectID:    "1",
				ObjectRepr:  "Public Item",
				Action:      core.ActionAdd,
				ChangeStats: `{"name":"Public Item"}`,
			},
			{
				ID:          2,
				Timestamp:   time.Now().Add(-2 * time.Minute),
				ModelName:   "items",
				ObjectID:    "2",
				ObjectRepr:  "Restricted Secret Record",
				Action:      core.ActionChange,
				ChangeStats: `{"note":{"old":"classified-old","new":"classified-new"}}`,
			},
			{
				ID:          3,
				Timestamp:   time.Now().Add(-1 * time.Minute),
				ModelName:   "items",
				ObjectID:    "3",
				ObjectRepr:  "Deleted Item",
				Action:      core.ActionDelete,
				ChangeStats: `{}`,
			},
		},
	}

	handler, token := newAuthenticatedActivityRouter(t, registry, history)

	for _, path := range []string{"/api/activity", "/api/activity?model=items"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			body := rec.Body.String()
			assert.NotContains(t, body, "Restricted Secret Record")
			assert.NotContains(t, body, "classified-old")
			assert.NotContains(t, body, "classified-new")

			var act ActivityResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &act))
			require.Equal(t, 2, act.Count)
			require.Len(t, act.Results, 2)
			assert.Equal(t, int64(3), act.Results[0].ID)
			assert.Equal(t, int64(1), act.Results[1].ID)
		})
	}
}
