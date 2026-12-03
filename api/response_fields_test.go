package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	gosazerrors "github.com/gosaz-dev/gosaz/errors"
	"github.com/gosaz-dev/gosaz/schema"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nonSerializableTestModel struct {
	schema.BaseSchema
	ID       int64  `json:"id" db:"id"`
	Username string `json:"username" db:"username"`
	Password string `json:"token" db:"secret_hash"`
}

func (nonSerializableTestModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id"),
		schema.StringField("username"),
		{Name: "secret", DBColumn: "secret_hash", Type: schema.TypeString, Editable: true, Serialize: false},
	}
}

func TestNonSerializableFields_ReturnsOnlySerializeFalseFields(t *testing.T) {
	got := NonSerializableFields(&nonSerializableTestModel{})
	require.Equal(t, []string{"secret", "secret_hash", "token", "Password"}, got)
}

type excludeResponseSerializer struct {
	*BaseSerializer
}

func newExcludeResponseSerializer() Serializer {
	return &excludeResponseSerializer{
		BaseSerializer: NewBaseSerializer(make(map[string]interface{})),
	}
}

func (s *excludeResponseSerializer) Fields() []string {
	return []string{"id", "username", "token"}
}

type excludeResponseQuerySet struct {
	mgr    *excludeResponseManager
	limit  int
	offset int
}

func (qs *excludeResponseQuerySet) Count(ctx context.Context) (int64, error) {
	return int64(len(qs.mgr.items)), nil
}

func (qs *excludeResponseQuerySet) Offset(n int) interface{} {
	qs.offset = n
	return qs
}

func (qs *excludeResponseQuerySet) Limit(n int) interface{} {
	qs.limit = n
	return qs
}

func (qs *excludeResponseQuerySet) All(ctx context.Context) ([]*nonSerializableTestModel, error) {
	start := qs.offset
	if start > len(qs.mgr.items) {
		start = len(qs.mgr.items)
	}
	end := start + qs.limit
	if qs.limit <= 0 || end > len(qs.mgr.items) {
		end = len(qs.mgr.items)
	}
	out := make([]*nonSerializableTestModel, 0, end-start)
	for i := start; i < end; i++ {
		cp := *qs.mgr.items[i]
		out = append(out, &cp)
	}
	return out, nil
}

type excludeResponseManager struct {
	mu     sync.Mutex
	items  []*nonSerializableTestModel
	nextID int64
}

func (m *excludeResponseManager) QuerySet() interface{} {
	return &excludeResponseQuerySet{mgr: m}
}

func (m *excludeResponseManager) Count(ctx context.Context) (int64, error) {
	return int64(len(m.items)), nil
}

func (m *excludeResponseManager) All(ctx context.Context) ([]*nonSerializableTestModel, error) {
	out := make([]*nonSerializableTestModel, len(m.items))
	for i := range m.items {
		cp := *m.items[i]
		out[i] = &cp
	}
	return out, nil
}

func (m *excludeResponseManager) Get(ctx context.Context, id int64) (interface{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.ID == id {
			cp := *item
			return &cp, nil
		}
	}
	return nil, gosazerrors.NewNotFoundErrorWithMessage("not found")
}

func (m *excludeResponseManager) Create(ctx context.Context, model interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := model.(*nonSerializableTestModel)
	if !ok {
		return errors.New("unexpected model type")
	}
	m.nextID++
	item.ID = m.nextID
	cp := *item
	m.items = append(m.items, &cp)
	return nil
}

func (m *excludeResponseManager) Update(ctx context.Context, model interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := model.(*nonSerializableTestModel)
	if !ok {
		return errors.New("unexpected model type")
	}
	for i, existing := range m.items {
		if existing.ID == item.ID {
			cp := *item
			m.items[i] = &cp
			return nil
		}
	}
	return gosazerrors.NewNotFoundErrorWithMessage("not found")
}

func (m *excludeResponseManager) Delete(ctx context.Context, model interface{}) error {
	return nil
}

func TestBaseViewSet_ExcludeResponseFields_OmitsFieldsInListRetrieveCreateUpdate(t *testing.T) {
	mgr := &excludeResponseManager{
		items: []*nonSerializableTestModel{
			{ID: 1, Username: "alice", Password: "secret1"},
		},
		nextID: 1,
	}
	vs := NewBaseViewSet(
		newExcludeResponseSerializer,
		mgr,
		&nonSerializableTestModel{},
	)
	vs.ExcludeResponseFields = NonSerializableFields(&nonSerializableTestModel{})

	router := NewRouter("/api")
	router.Register("users", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	decodeMap := func(t *testing.T, rec *httptest.ResponseRecorder) map[string]interface{} {
		t.Helper()
		var m map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
		return m
	}

	// List
	req := httptest.NewRequest(http.MethodGet, "/api/users/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var listResp struct {
		Results []map[string]interface{} `json:"results"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listResp))
	require.Len(t, listResp.Results, 1)
	assert.NotContains(t, listResp.Results[0], "token")
	assert.Contains(t, listResp.Results[0], "username")

	// Retrieve
	req = httptest.NewRequest(http.MethodGet, "/api/users/1", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	m := decodeMap(t, rec)
	assert.NotContains(t, m, "token")
	assert.Contains(t, m, "username")

	// Create
	req = httptest.NewRequest(http.MethodPost, "/api/users/", bytes.NewBufferString(`{"username":"bob","token":"secret2"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	m = decodeMap(t, rec)
	assert.NotContains(t, m, "token")
	assert.Equal(t, "bob", m["username"])

	// Update
	req = httptest.NewRequest(http.MethodPut, "/api/users/1", bytes.NewBufferString(`{"username":"alice2","token":"newsecret"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	m = decodeMap(t, rec)
	assert.NotContains(t, m, "token")
	assert.Equal(t, "alice2", m["username"])
}

func TestBaseViewSetSchemaHiddenFieldsStayOutOfEveryCRUDResponse(t *testing.T) {
	mgr := &excludeResponseManager{items: []*nonSerializableTestModel{{ID: 1, Username: "alice", Password: "secret1"}}, nextID: 1}
	vs := NewBaseViewSet(newExcludeResponseSerializer, mgr, &nonSerializableTestModel{})
	router := NewRouter("/api")
	router.Register("users", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		list                     bool
	}{
		{"list", http.MethodGet, "/api/users/", "", http.StatusOK, true},
		{"detail", http.MethodGet, "/api/users/1", "", http.StatusOK, false},
		{"create", http.MethodPost, "/api/users/", `{"username":"bob","token":"secret2"}`, http.StatusCreated, false},
		{"update", http.MethodPut, "/api/users/1", `{"username":"alice2","token":"secret3"}`, http.StatusOK, false},
		{"partial update", http.MethodPatch, "/api/users/1", `{"username":"alice3"}`, http.StatusOK, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			var response map[string]interface{}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			if tc.list {
				rows, ok := response["results"].([]interface{})
				require.True(t, ok)
				require.Len(t, rows, 1)
				response = rows[0].(map[string]interface{})
			}
			assert.NotContains(t, response, "token")
			assert.Contains(t, response, "username")
		})
	}
}

type nestedPrivateModel struct {
	schema.BaseSchema
	Name   string `json:"name" db:"name"`
	Secret string `json:"secret" db:"secret"`
}

func (nestedPrivateModel) Fields() []schema.Field {
	return []schema.Field{schema.StringField("name"), schema.StringField("secret", schema.WriteOnly())}
}

type parentPrivateModel struct {
	schema.BaseSchema
	Child    *nestedPrivateModel   `json:"child"`
	Children []*nestedPrivateModel `json:"children"`
}

func TestResponseVisibilityOmitsWriteOnlyFieldsInNestedRelations(t *testing.T) {
	model := &parentPrivateModel{
		Child:    &nestedPrivateModel{Name: "visible", Secret: "hidden"},
		Children: []*nestedPrivateModel{{Name: "also visible", Secret: "also hidden"}},
	}
	response := SerializeModel(model)
	child, ok := response["child"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "visible", child["name"])
	assert.NotContains(t, child, "secret")
	children, ok := response["children"].([]map[string]interface{})
	require.True(t, ok)
	require.Len(t, children, 1)
	assert.Equal(t, "also visible", children[0]["name"])
	assert.NotContains(t, children[0], "secret")
}

type nonEditableTestModel struct {
	schema.BaseSchema
	ID        int64  `json:"id" db:"id"`
	CreatedBy string `json:"created_by" db:"created_by_col"`
	Title     string `json:"title" db:"title"`
}

func (nonEditableTestModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id"),
		{Name: "created_by", DBColumn: "created_by_col", Type: schema.TypeString, Editable: false, Serialize: true},
		schema.StringField("title"),
	}
}

func TestNonEditableFields_ReturnsOnlyEditableFalseFields(t *testing.T) {
	got := NonEditableFields(&nonEditableTestModel{})
	require.Contains(t, got, "created_by")
	require.Contains(t, got, "created_by_col")
	assert.NotContains(t, got, "title")
	assert.NotContains(t, got, "id")
	assert.Nil(t, NonEditableFields(struct{}{}))
	assert.Nil(t, NonEditableFields(nil))
}

type camelReadOnlyModel struct {
	schema.BaseSchema
	ID        int64  `json:"id" db:"id"`
	Title     string `json:"title" db:"title"`
	CreatedAt string `json:"createdAt" db:"created_at"`
}

func (camelReadOnlyModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title"),
		{Name: "created_at", DBColumn: "created_at", Type: schema.TypeString, Editable: false, Serialize: true},
	}
}

type camelReadOnlyManager struct {
	unusedListOperations
	item *camelReadOnlyModel
}

func (m *camelReadOnlyManager) Create(_ context.Context, model interface{}) error {
	item := model.(*camelReadOnlyModel)
	item.ID = 1
	copy := *item
	m.item = &copy
	return nil
}

func (m *camelReadOnlyManager) Get(_ context.Context, id int64) (interface{}, error) {
	if m.item == nil || m.item.ID != id {
		return nil, gosazerrors.NewNotFoundErrorWithMessage("not found")
	}
	copy := *m.item
	return &copy, nil
}

func (m *camelReadOnlyManager) Update(_ context.Context, model interface{}) error {
	copy := *model.(*camelReadOnlyModel)
	m.item = &copy
	return nil
}

func (*camelReadOnlyManager) Delete(context.Context, interface{}) error { return nil }

func TestBaseViewSet_ReadOnlyJSONAliasIgnoredOnCreateUpdateAndPatch(t *testing.T) {
	mgr := &camelReadOnlyManager{}
	vs := NewBaseViewSet(newExcludeResponseSerializer, mgr, &camelReadOnlyModel{})
	vs.ReadOnlyRequestFields = NonEditableFields(&camelReadOnlyModel{})
	assert.Contains(t, vs.ReadOnlyRequestFields, "createdAt")

	router := NewRouter("/api")
	router.Register("items", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	req := httptest.NewRequest(http.MethodPost, "/api/items/", bytes.NewBufferString(`{"title":"created","createdAt":"attacker"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mgr.item)
	assert.Empty(t, mgr.item.CreatedAt)

	mgr.item.CreatedAt = "database-owned"
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		req = httptest.NewRequest(method, "/api/items/1", bytes.NewBufferString(`{"title":"updated","createdAt":"attacker"}`))
		req.Header.Set("Content-Type", "application/json")
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "database-owned", mgr.item.CreatedAt)
	}
}
