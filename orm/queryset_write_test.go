package orm

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type bulkUpdateTestItem struct {
	schema.BaseSchema
	ID     int64  `db:"id"`
	Name   string `db:"name"`
	Status string `db:"status"`
}

func (bulkUpdateTestItem) Meta() schema.Meta {
	return schema.Meta{TableName: "bulk_update_test_items"}
}

func (bulkUpdateTestItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name"),
		schema.StringField("status"),
	}
}

func (bulkUpdateTestItem) Relations() []schema.Relation {
	return []schema.Relation{}
}

func (bulkUpdateTestItem) Hooks() *schema.ModelHooks {
	return nil
}

// BulkUpdate issues one update per entry
func TestBulkUpdateIssuesOneUpdatePerEntry(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "bulk_update_test.sqlite")
	database, err := db.NewDB(dbPath)
	require.NoError(t, err)
	defer database.Close()

	_, err = database.Exec(`
		CREATE TABLE bulk_update_test_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			status TEXT NOT NULL
		);
		INSERT INTO bulk_update_test_items (name, status) VALUES ('item1', 'pending');
		INSERT INTO bulk_update_test_items (name, status) VALUES ('item2', 'pending');
	`)
	require.NoError(t, err)

	qs, err := NewQuerySet[bulkUpdateTestItem]("bulk_update_test_items")
	require.NoError(t, err)
	qs = qs.SetDB(database)

	updates := []UpdateMap{
		{"status": "in_progress"},
		{"status": "completed"},
	}

	err = qs.BulkUpdate(ctx, updates)
	require.NoError(t, err)

	// Verify the sequential updates were applied
	rows, err := database.Query("SELECT status FROM bulk_update_test_items ORDER BY id")
	require.NoError(t, err)
	defer rows.Close()

	var statuses []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		statuses = append(statuses, s)
	}
	require.Len(t, statuses, 2)
	assert.Equal(t, "completed", statuses[0])
	assert.Equal(t, "completed", statuses[1])
}

func TestBulkUpdateRollsBackAtomicallyOnError(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "bulk_update_rollback.sqlite")
	database, err := db.NewDB(dbPath)
	require.NoError(t, err)
	defer database.Close()

	_, err = database.Exec(`
		CREATE TABLE bulk_update_test_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			status TEXT NOT NULL
		);
		INSERT INTO bulk_update_test_items (name, status) VALUES ('item1', 'pending');
		INSERT INTO bulk_update_test_items (name, status) VALUES ('item2', 'pending');
	`)
	require.NoError(t, err)

	qs, err := NewQuerySet[bulkUpdateTestItem]("bulk_update_test_items")
	require.NoError(t, err)
	qs = qs.SetDB(database)

	err = qs.BulkUpdate(ctx, []UpdateMap{
		{"status": "in_progress"},
		{"nonexistent_field": "boom"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BulkUpdate failed at index 1")

	rows, err := database.Query("SELECT status FROM bulk_update_test_items ORDER BY id")
	require.NoError(t, err)
	defer rows.Close()

	var statuses []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		statuses = append(statuses, s)
	}
	require.Len(t, statuses, 2)
	assert.Equal(t, "pending", statuses[0])
	assert.Equal(t, "pending", statuses[1])
}

func TestBulkUpdateUsesCallerTransaction(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "bulk_update_caller_tx.sqlite")
	database, err := db.NewDB(dbPath)
	require.NoError(t, err)
	defer database.Close()

	_, err = database.Exec(`
		CREATE TABLE bulk_update_test_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			status TEXT NOT NULL
		);
		INSERT INTO bulk_update_test_items (name, status) VALUES ('item1', 'pending');
	`)
	require.NoError(t, err)

	err = database.WithTx(ctx, func(tx *db.Tx) error {
		qs, err := NewQuerySet[bulkUpdateTestItem]("bulk_update_test_items")
		require.NoError(t, err)
		qs = qs.SetDB(tx)

		if err := qs.BulkUpdate(ctx, []UpdateMap{{"status": "completed"}}); err != nil {
			return err
		}
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)

	var status string
	require.NoError(t, database.QueryRow("SELECT status FROM bulk_update_test_items WHERE id = 1").Scan(&status))
	assert.Equal(t, "pending", status)
}
