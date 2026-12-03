package core

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type privateHistoryModel struct {
	schema.BaseSchema
	ID     int64
	Name   string
	Secret string `db:"private_value" json:"credential"`
}

func (privateHistoryModel) Fields() []schema.Field {
	return []schema.Field{schema.StringField("name"), schema.StringField("private_value", schema.WriteOnly())}
}

type privateLabelModel struct {
	schema.BaseSchema
	ID   int64
	Name string
}

func (privateLabelModel) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary()), schema.StringField("name", schema.WriteOnly())}
}

func TestObjectLabelAndAuditReprExcludeWriteOnlyName(t *testing.T) {
	history := NewMemoryHistoryManager()
	admin, err := NewAdmin[privateLabelModel](privateLabelModel{}, nil, &Config[privateLabelModel]{HistoryManager: history})
	require.NoError(t, err)
	obj := &privateLabelModel{ID: 7, Name: "synthetic-secret"}
	assert.Equal(t, "privateLabelModel #7", admin.getObjectLabel(obj))
	require.NoError(t, admin.LogAction(context.Background(), nil, "7", admin.getObjectLabel(obj), ActionChange, "{}"))
	entries, err := history.GetHistory(context.Background(), admin.ModelName(), "7")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "privateLabelModel #7", entries[0].ObjectRepr)
}
func TestHistoryNeverStoresWriteOnlyChanges(t *testing.T) {
	history := NewMemoryHistoryManager()
	admin, err := NewAdmin[privateHistoryModel](privateHistoryModel{}, nil, &Config[privateHistoryModel]{HistoryManager: history})
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, admin.LogAction(ctx, "operator", "7", "item", ActionChange, `{"name":"public","credential":"synthetic-private","private_value":"synthetic-private","Secret":"synthetic-private"}`))
	entries, err := history.GetHistory(ctx, admin.ModelName(), "7")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.NotContains(t, entries[0].ChangeStats, "synthetic-private")
	assert.Contains(t, entries[0].ChangeStats, "public")
	// Old stored entries must also be filtered on reads without mutating storage.
	require.NoError(t, history.LogAction(ctx, LogEntry{ModelName: admin.ModelName(), ObjectID: "7", ChangeStats: `{"private_value":"legacy-private","name":"old"}`}))
	entries, err = admin.GetHistory(ctx, "7")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, entry := range entries {
		assert.NotContains(t, entry.ChangeStats, "private")
	}
	raw, err := history.GetHistory(ctx, admin.ModelName(), "7")
	require.NoError(t, err)
	assert.Contains(t, raw[0].ChangeStats, "legacy-private", "read filtering must not rewrite stored audit rows")

	// New {old, new} diff entries must also be filtered on read for both old and new.
	require.NoError(t, history.LogAction(ctx, LogEntry{
		ModelName:   admin.ModelName(),
		ObjectID:    "7",
		Action:      ActionChange,
		ChangeStats: `{"private_value":{"old":"old-secret","new":"new-secret"},"credential":{"old":"c1","new":"c2"},"name":{"old":"old-name","new":"new-name"}}`,
	}))
	entries, err = admin.GetHistory(ctx, "7")
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.NotContains(t, entries[0].ChangeStats, "old-secret")
	assert.NotContains(t, entries[0].ChangeStats, "new-secret")
	assert.NotContains(t, entries[0].ChangeStats, "private_value")
	assert.NotContains(t, entries[0].ChangeStats, "credential")
	var diffParsed map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(entries[0].ChangeStats), &diffParsed))
	assert.Equal(t, map[string]map[string]any{
		"name": {"old": "old-name", "new": "new-name"},
	}, diffParsed)
}

type diffAuditItem struct {
	schema.BaseSchema
	ID     int64  `db:"id" json:"id"`
	Name   string `db:"name" json:"name"`
	Email  string `db:"email" json:"email"`
	Secret string `db:"secret" json:"secret"`
}

func (diffAuditItem) Meta() schema.Meta {
	return schema.Meta{TableName: "diff_audit_items"}
}

func (diffAuditItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.StringField("email"),
		schema.StringField("secret", schema.WriteOnly()),
	}
}

func TestUpdateObjectRecordsChangedOldNewDiffExcludingHiddenFields(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history_diff.sqlite")
	database, err := db.NewDB(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE diff_audit_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			email TEXT,
			secret TEXT
		);
	`)
	require.NoError(t, err)

	manager, err := orm.NewManagerWithDB[diffAuditItem]("diff_audit_items", database)
	require.NoError(t, err)

	history := NewMemoryHistoryManager()
	adm, err := NewAdmin[diffAuditItem](diffAuditItem{}, manager, &Config[diffAuditItem]{HistoryManager: history})
	require.NoError(t, err)

	ctx := context.Background()
	createdAny, err := adm.CreateObject(ctx, map[string]any{
		"name":   "Alpha",
		"email":  "alpha@example.com",
		"secret": "initial-secret",
	})
	require.NoError(t, err)
	created := createdAny.(*diffAuditItem)
	idStr := fmt.Sprintf("%d", created.ID)

	// Update: name changes, email stays identical, secret changes (must never be logged).
	_, err = adm.UpdateObject(ctx, created.ID, map[string]any{
		"name":   "Beta",
		"email":  "alpha@example.com",
		"secret": "updated-secret",
	})
	require.NoError(t, err)

	entries, err := adm.GetHistory(ctx, idStr)
	require.NoError(t, err)
	require.Len(t, entries, 2)

	changeEntry := entries[0]
	assert.Equal(t, ActionChange, changeEntry.Action)
	assert.NotContains(t, changeEntry.ChangeStats, "initial-secret")
	assert.NotContains(t, changeEntry.ChangeStats, "updated-secret")
	assert.NotContains(t, changeEntry.ChangeStats, "secret")
	assert.NotContains(t, changeEntry.ChangeStats, "email", "unchanged field must not be recorded")

	var diff map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(changeEntry.ChangeStats), &diff))
	assert.Equal(t, map[string]map[string]any{
		"name": {"old": "Alpha", "new": "Beta"},
	}, diff)

	// Add entry keeps current flat format (without hidden fields).
	addEntry := entries[1]
	assert.Equal(t, ActionAdd, addEntry.Action)
	var addMap map[string]any
	require.NoError(t, json.Unmarshal([]byte(addEntry.ChangeStats), &addMap))
	assert.Equal(t, map[string]any{
		"name":  "Alpha",
		"email": "alpha@example.com",
	}, addMap)

	// Delete entry keeps current empty ChangeStats format.
	require.NoError(t, adm.DeleteObject(ctx, created.ID))
	entries, err = adm.GetHistory(ctx, idStr)
	require.NoError(t, err)
	require.Len(t, entries, 3)
	assert.Equal(t, ActionDelete, entries[0].Action)
	assert.Equal(t, "", entries[0].ChangeStats)
}
