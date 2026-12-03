package core

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type dateRangeListItem struct {
	schema.BaseSchema
	ID        int64     `db:"id" json:"id"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

func (dateRangeListItem) Meta() schema.Meta {
	return schema.Meta{TableName: "date_range_list_items"}
}

func (dateRangeListItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.DateTimeField("created_at"),
	}
}

func setupDateRangeListAdmin(t *testing.T) *Admin[dateRangeListItem] {
	t.Helper()

	database, err := db.NewDB(filepath.Join(t.TempDir(), "date_range.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	_, err = database.Exec(`
		CREATE TABLE date_range_list_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			created_at DATETIME NOT NULL
		)
	`)
	require.NoError(t, err)

	_, err = database.Exec(
		`INSERT INTO date_range_list_items (created_at) VALUES (?)`,
		time.Date(2026, time.January, 31, 14, 30, 0, 0, time.UTC),
	)
	require.NoError(t, err)

	manager, err := orm.NewManagerWithDB[dateRangeListItem]("date_range_list_items", database)
	require.NoError(t, err)
	admin, err := NewAdmin(dateRangeListItem{}, manager, &Config[dateRangeListItem]{})
	require.NoError(t, err)
	return admin
}

func TestDateTimeRangeUpperBoundIncludesTheEntireDay(t *testing.T) {
	admin := setupDateRangeListAdmin(t)

	response, err := admin.ListObjects(context.Background(), ListParams{
		Filters: map[string]interface{}{
			"created_at__gte": "2026-01-31",
			"created_at__lte": "2026-01-31",
		},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), response.Count)

	response, err = admin.ListObjects(context.Background(), ListParams{
		Filters: map[string]interface{}{
			"created_at__lte": "2026-01-30",
		},
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), response.Count)
}
