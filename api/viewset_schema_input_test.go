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
	"time"

	gosazerrors "github.com/gosaz-dev/gosaz/errors"
	"github.com/gosaz-dev/gosaz/schema"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type schemaInputModel struct {
	schema.BaseSchema
	ID           int64     `json:"id" db:"id"`
	LargeNumber  int64     `json:"large_number" db:"large_number"`
	Metadata     []byte    `json:"metadata" db:"metadata"`
	Payload      []byte    `json:"payload" db:"payload"`
	StartsAt     time.Time `json:"starts_at" db:"starts_at"`
	DateOnly     time.Time `json:"date_only" db:"date_only"`
	OccurredAt   time.Time `json:"occurred_at" db:"occurred_at"`
	Status       string    `json:"status" db:"status"`
	Title        string    `json:"title" db:"title"`
	HookObserved int64     `json:"-" db:"-"`
}

type typedJSONDetails struct {
	Enabled bool   `json:"enabled"`
	Label   string `json:"label"`
}

type typedJSONModel struct {
	schema.BaseSchema
	Tags     []string               `json:"tags" db:"tags"`
	Details  typedJSONDetails       `json:"details" db:"details"`
	Settings map[string]interface{} `json:"settings" db:"settings"`
}

func (typedJSONModel) Fields() []schema.Field {
	return []schema.Field{
		schema.JSONField("tags"),
		schema.JSONField("details"),
		schema.JSONField("settings"),
	}
}

type requiredSchemaModel struct {
	schema.BaseSchema
	ID   int64  `json:"id" db:"id"`
	Name string `json:"display_name" db:"display_name_col"`
}

func (requiredSchemaModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		{Name: "name", DBColumn: "display_name_col", Type: schema.TypeString, Required: true, Editable: true, Serialize: true},
	}
}

type requiredSchemaManager struct {
	unusedListOperations
	createCalled bool
}

type writeOnlySchemaModel struct {
	schema.BaseSchema
	ID       int64  `json:"id" db:"id"`
	Password string `json:"-" db:"password_hash"`
}

func (writeOnlySchemaModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		{Name: "password", DBColumn: "password_hash", Type: schema.TypeString, Required: true, Editable: true, Serialize: false},
	}
}

type writeOnlySchemaManager struct {
	unusedListOperations
	stored *writeOnlySchemaModel
}

func (m *writeOnlySchemaManager) Create(_ context.Context, model interface{}) error {
	item := model.(*writeOnlySchemaModel)
	item.ID = 1
	copy := *item
	m.stored = &copy
	return nil
}

func (m *writeOnlySchemaManager) Get(context.Context, int64) (interface{}, error) {
	copy := *m.stored
	return &copy, nil
}

func (*writeOnlySchemaManager) Update(context.Context, interface{}) error { return nil }
func (*writeOnlySchemaManager) Delete(context.Context, interface{}) error { return nil }

func TestBaseViewSet_CreateAcceptsJSONIgnoredWriteOnlySchemaField(t *testing.T) {
	mgr := &writeOnlySchemaManager{}
	vs := NewBaseViewSet(newSchemaInputSerializer, mgr, &writeOnlySchemaModel{})
	vs.ExcludeResponseFields = NonSerializableFields(&writeOnlySchemaModel{})
	router := NewRouter("/api")
	router.Register("users", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	rec := performSchemaInputRequest(t, handler, http.MethodPost, "/api/users/", `{"password":"secret"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mgr.stored)
	assert.Equal(t, "secret", mgr.stored.Password)
	assert.NotContains(t, rec.Body.String(), "password")
	assert.NotContains(t, rec.Body.String(), "secret")
}

func TestPopulateFromMap_ResolvesSchemaAndDatabaseAliases(t *testing.T) {
	for _, alias := range []string{"name", "display_name_col", "display_name", "Name"} {
		t.Run(alias, func(t *testing.T) {
			model := &requiredSchemaModel{}
			require.NoError(t, populateFromMap(model, map[string]interface{}{alias: "resolved"}))
			assert.Equal(t, "resolved", model.Name)
		})
	}
}

func (m *requiredSchemaManager) Create(_ context.Context, model interface{}) error {
	m.createCalled = true
	model.(*requiredSchemaModel).ID = 1
	return nil
}

func (*requiredSchemaManager) Get(context.Context, int64) (interface{}, error) {
	return &requiredSchemaModel{ID: 1}, nil
}

func (*requiredSchemaManager) Update(context.Context, interface{}) error { return nil }
func (*requiredSchemaManager) Delete(context.Context, interface{}) error { return nil }

func (schemaInputModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("large_number"),
		schema.JSONField("metadata"),
		schema.BytesField("payload"),
		schema.TimeField("starts_at"),
		schema.DateField("date_only"),
		schema.DateTimeField("occurred_at"),
		schema.StringField("status", schema.Required(), schema.Default("draft")),
		schema.StringField("title"),
	}
}

func (m *schemaInputModel) Validate() error {
	if m.Status == "" {
		return errors.New("status is required")
	}
	return nil
}

func (m *schemaInputModel) BeforeCreate(context.Context) error {
	m.HookObserved = m.ID
	return nil
}

type schemaInputSerializer struct{ *BaseSerializer }

func newSchemaInputSerializer() Serializer {
	return &schemaInputSerializer{BaseSerializer: NewBaseSerializer(make(map[string]interface{}))}
}

type schemaInputManager struct {
	unusedListOperations
	mu     sync.Mutex
	items  map[int64]*schemaInputModel
	nextID int64
	last   *schemaInputModel
}

func (m *schemaInputManager) Create(ctx context.Context, model interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item := model.(*schemaInputModel)
	if err := item.BeforeCreate(ctx); err != nil {
		return err
	}
	m.nextID++
	item.ID = m.nextID
	cp := *item
	m.last = &cp
	if m.items == nil {
		m.items = make(map[int64]*schemaInputModel)
	}
	m.items[item.ID] = &cp
	return nil
}

func (m *schemaInputManager) Get(_ context.Context, id int64) (interface{}, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[id]
	if !ok {
		return nil, gosazerrors.NewNotFoundErrorWithMessage("not found")
	}
	cp := *item
	return &cp, nil
}

func (m *schemaInputManager) Update(_ context.Context, model interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	item := model.(*schemaInputModel)
	cp := *item
	m.items[item.ID] = &cp
	m.last = &cp
	return nil
}

func (*schemaInputManager) Delete(context.Context, interface{}) error { return nil }

func newSchemaInputHandler(mgr *schemaInputManager) *gosazhttp.Router {
	vs := NewBaseViewSet(newSchemaInputSerializer, mgr, &schemaInputModel{})
	vs.ReadOnlyRequestFields = NonEditableFields(&schemaInputModel{})
	router := NewRouter("/api")
	router.Register("items", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)
	return handler
}

func performSchemaInputRequest(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestPopulateFromMap_UsesSchemaTypeForJSONAndBytes(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		want  string
	}{
		{name: "array", value: []interface{}{json.Number("1"), json.Number("2")}, want: `[1,2]`},
		{name: "string", value: "text", want: `"text"`},
		{name: "number", value: json.Number("42"), want: `42`},
		{name: "object", value: map[string]interface{}{"enabled": true}, want: `{"enabled":true}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &schemaInputModel{}
			require.NoError(t, populateFromMap(model, map[string]interface{}{"metadata": tt.value}))
			assert.JSONEq(t, tt.want, string(model.Metadata))
		})
	}

	model := &schemaInputModel{}
	require.NoError(t, populateFromMap(model, map[string]interface{}{"payload": "aGVsbG8="}))
	assert.Equal(t, []byte("hello"), model.Payload)
}

func TestBaseViewSet_CreateRejectsJSONObjectForBytesSchemaField(t *testing.T) {
	mgr := &schemaInputManager{}
	rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{"payload":{"x":1}}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Nil(t, mgr.last)
}

func TestPopulateFromMap_JSONSchemaSupportsConcreteGoTypes(t *testing.T) {
	model := &typedJSONModel{}
	err := populateFromMap(model, map[string]interface{}{
		"tags":     []interface{}{"read", "write"},
		"details":  map[string]interface{}{"enabled": true, "label": "primary"},
		"settings": map[string]interface{}{"retries": json.Number("3")},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"read", "write"}, model.Tags)
	assert.Equal(t, typedJSONDetails{Enabled: true, Label: "primary"}, model.Details)
	assert.Equal(t, float64(3), model.Settings["retries"])
}

func TestBaseViewSet_Create_PreservesLargeInteger(t *testing.T) {
	mgr := &schemaInputManager{}
	rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{"large_number":9007199254740993}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mgr.last)
	assert.Equal(t, int64(9007199254740993), mgr.last.LargeNumber)
}

func TestBaseViewSet_RejectsJSONNullBodies(t *testing.T) {
	t.Run("create", func(t *testing.T) {
		mgr := &schemaInputManager{}
		rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `null`)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		assert.Empty(t, mgr.items)
		assert.Nil(t, mgr.last)
	})

	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			original := &schemaInputModel{ID: 1, Status: "published", Title: "unchanged"}
			mgr := &schemaInputManager{items: map[int64]*schemaInputModel{1: original}, nextID: 1}
			rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), method, "/api/items/1", `null`)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Equal(t, "unchanged", mgr.items[1].Title)
			assert.Nil(t, mgr.last)
		})
	}
}

func TestBaseViewSet_Create_ValidatesRequiredSchemaFieldWithoutTags(t *testing.T) {
	mgr := &requiredSchemaManager{}
	vs := NewBaseViewSet(newSchemaInputSerializer, mgr, &requiredSchemaModel{})
	router := NewRouter("/api")
	router.Register("required-items", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	rec := performSchemaInputRequest(t, handler, http.MethodPost, "/api/required-items/", `{}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"display_name"`)
	assert.False(t, mgr.createCalled)
}

// TestBaseViewSet_Update_RequiresRequiredFieldsOnPut pins PUT as a full
// update: a required field missing from the body is a 400, where it used to
// keep its stored value as PATCH does.
func TestBaseViewSet_Update_RequiresRequiredFieldsOnPut(t *testing.T) {
	vs := NewBaseViewSet(newSchemaInputSerializer, &storedRequiredSchemaManager{}, &requiredSchemaModel{})
	router := NewRouter("/api")
	router.Register("required-items", vs)
	handler := gosazhttp.NewRouter()
	router.RegisterRoutes(handler)

	rec := performSchemaInputRequest(t, handler, http.MethodPut, "/api/required-items/1", `{"id":1}`)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"display_name"`)

	rec = performSchemaInputRequest(t, handler, http.MethodPut, "/api/required-items/1", `{"display_name":"full"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = performSchemaInputRequest(t, handler, http.MethodPatch, "/api/required-items/1", `{"id":1}`)
	require.Equal(t, http.StatusOK, rec.Code, "PATCH stays partial: %s", rec.Body.String())
}

// storedRequiredSchemaManager serves one valid stored requiredSchemaModel.
type storedRequiredSchemaManager struct{ requiredSchemaManager }

func (*storedRequiredSchemaManager) Get(context.Context, int64) (interface{}, error) {
	return &requiredSchemaModel{ID: 1, Name: "stored"}, nil
}

func TestBaseViewSet_Create_RejectsInvalidByteArrays(t *testing.T) {
	for _, body := range []string{
		`{"payload":[300]}`,
		`{"payload":[1,"x"]}`,
	} {
		t.Run(body, func(t *testing.T) {
			mgr := &schemaInputManager{}
			rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", body)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Nil(t, mgr.last)
		})
	}
}

func TestBaseViewSet_Create_AcceptsIntegralByteArray(t *testing.T) {
	mgr := &schemaInputManager{}
	rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{"payload":[0,1.0,255]}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mgr.last)
	assert.Equal(t, []byte{0, 1, 255}, mgr.last.Payload)
}

// A TimeField is a timestamp column (TIMESTAMP WITH TIME ZONE): the API
// reads and writes it with its date, so a response sent back as a PUT body
// keeps the stored value. A bare time of day is rejected, not stored with a
// zero date.
func TestPopulateFromMap_UsesSchemaTemporalFormats(t *testing.T) {
	model := &schemaInputModel{}
	require.NoError(t, populateFromMap(model, map[string]interface{}{"starts_at": "2026-09-17T14:30:00Z"}))
	assert.Equal(t, 2026, model.StartsAt.Year())
	assert.Equal(t, 14, model.StartsAt.Hour())
	assert.Error(t, populateFromMap(&schemaInputModel{}, map[string]interface{}{"starts_at": "14:30:00"}))

	model = &schemaInputModel{}
	require.NoError(t, populateFromMap(model, map[string]interface{}{"occurred_at": "2026-09-17T14:30:00Z"}))
	assert.Equal(t, 2026, model.OccurredAt.Year())
}

func TestBaseViewSet_TemporalFieldsRoundTripThroughCreateAndUpdate(t *testing.T) {
	mgr := &schemaInputManager{}
	handler := newSchemaInputHandler(mgr)
	body := `{"starts_at":"2026-09-19T14:30:05Z","date_only":"2026-09-19","occurred_at":"2026-09-19T14:30:05Z"}`

	created := performSchemaInputRequest(t, handler, http.MethodPost, "/api/items/", body)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var response map[string]interface{}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &response))
	assert.Equal(t, "2026-09-19T14:30:05Z", response["starts_at"])
	assert.Equal(t, "2026-09-19", response["date_only"])

	updateBody, err := json.Marshal(response)
	require.NoError(t, err)
	updated := performSchemaInputRequest(t, handler, http.MethodPut, "/api/items/1", string(updateBody))
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.NoError(t, json.Unmarshal(updated.Body.Bytes(), &response))
	assert.Equal(t, "2026-09-19T14:30:05Z", response["starts_at"])
	assert.Equal(t, "2026-09-19", response["date_only"])
}

func TestBaseViewSet_Create_IgnoresAutoIncrementIDBeforeHooks(t *testing.T) {
	mgr := &schemaInputManager{}
	rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{"id":999}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, mgr.last)
	assert.Zero(t, mgr.last.HookObserved)
	assert.Equal(t, int64(1), mgr.last.ID)
}

func TestBaseViewSet_Create_AppliesSchemaDefaultsBeforeValidation(t *testing.T) {
	t.Run("omitted", func(t *testing.T) {
		mgr := &schemaInputManager{}
		rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		require.NotNil(t, mgr.last)
		assert.Equal(t, "draft", mgr.last.Status)
	})

	t.Run("supplied", func(t *testing.T) {
		mgr := &schemaInputManager{}
		rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPost, "/api/items/", `{"status":"published"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		require.NotNil(t, mgr.last)
		assert.Equal(t, "published", mgr.last.Status)
	})

	t.Run("update unaffected", func(t *testing.T) {
		mgr := &schemaInputManager{items: map[int64]*schemaInputModel{1: {ID: 1, Status: "published"}}, nextID: 1}
		rec := performSchemaInputRequest(t, newSchemaInputHandler(mgr), http.MethodPatch, "/api/items/1", `{"title":"updated"}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, mgr.last)
		assert.Equal(t, "published", mgr.last.Status)
	})
}

type hiddenPrivilegeModel struct {
	schema.BaseSchema
	ID          int64  `json:"id" db:"id"`
	IsSuperuser bool   `json:"-" db:"is_superuser"`
	Secret      string `json:"-" db:"secret"`
}

func (hiddenPrivilegeModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		// Serialized by default: hidden only by the json tag, so not write-only.
		schema.BoolField("is_superuser"),
		// Write-only but not editable.
		{Name: "secret", DBColumn: "secret", Type: schema.TypeString, Editable: false, Serialize: false},
	}
}

func TestPopulateFromMap_HiddenFieldsWritableOnlyWhenSchemaWriteOnly(t *testing.T) {
	model := &hiddenPrivilegeModel{}
	err := populateFromMap(model, map[string]interface{}{
		"is_superuser": true,
		"IsSuperuser":  true,
		"secret":       "x",
	})
	require.NoError(t, err)
	assert.False(t, model.IsSuperuser, "a json:\"-\" field that the schema serializes must not be writable")
	assert.Empty(t, model.Secret, "a json:\"-\" field that is not editable must not be writable")
}

type writeOnlyPasswordModel struct {
	schema.BaseSchema
	ID       int64  `json:"id" db:"id"`
	Password string `json:"-" db:"password"`
}

func (writeOnlyPasswordModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		{Name: "password", DBColumn: "password", Type: schema.TypeString, Editable: true, Serialize: false},
	}
}

func TestPopulateFromMap_SentinelJSONKeyDoesNotReachHiddenField(t *testing.T) {
	model := &writeOnlyPasswordModel{}
	require.NoError(t, populateFromMap(model, map[string]interface{}{"-": "replacement"}))
	assert.Empty(t, model.Password, `a "-" request key must not write a json:"-" field`)

	model = &writeOnlyPasswordModel{}
	require.NoError(t, populateFromMap(model, map[string]interface{}{"password": "expected", "-": "replacement"}))
	assert.Equal(t, "expected", model.Password)
}
