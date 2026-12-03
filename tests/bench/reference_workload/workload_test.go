package referenceworkload_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/dialect"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	_ "github.com/lib/pq"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type benchCustomer struct {
	schema.BaseSchema
	ID    int64  `db:"id"`
	Name  string `db:"name"`
	Email string `db:"email"`
}

func (benchCustomer) Meta() schema.Meta {
	return schema.Meta{TableName: "bench_customers"}
}

func (benchCustomer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.StringField("email", schema.Required()),
	}
}

type benchOrder struct {
	schema.BaseSchema
	ID         int64   `db:"id"`
	CustomerID int64   `db:"customer_id"`
	Status     string  `db:"status"`
	TotalCents int64   `db:"total_cents"`
	Notes      string  `db:"notes"`
	CreatedAt  float64 `db:"created_at"`
}

func (benchOrder) Meta() schema.Meta {
	return schema.Meta{TableName: "bench_orders"}
}

func (benchOrder) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("customer_id", schema.Required()),
		schema.StringField("status", schema.Required()),
		schema.Int64Field("total_cents", schema.Default(int64(0))),
		schema.StringField("notes", schema.Optional()),
		schema.Float64Field("created_at", schema.Default(0.0)),
	}
}

type countingDBTX struct {
	inner   orm.DBTX
	queries atomic.Int64
}

func (c *countingDBTX) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	c.queries.Add(1)
	return c.inner.ExecContext(ctx, query, args...)
}

func (c *countingDBTX) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.queries.Add(1)
	return c.inner.QueryContext(ctx, query, args...)
}

func (c *countingDBTX) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	c.queries.Add(1)
	return c.inner.QueryRowContext(ctx, query, args...)
}

type countingConn struct {
	database *db.DB
	tx       *countingDBTX
}

func (c *countingConn) DBTX() (orm.DBTX, error) {
	return c.tx, nil
}

func (c *countingConn) Dialect() (dialect.Dialect, error) {
	return c.database.Dialect(), nil
}

func openWorkloadDB(tb testing.TB, customers, orders int) (*db.DB, *countingConn) {
	tb.Helper()

	var database *db.DB
	var err error
	if dsn := os.Getenv("GOSAZ_TEST_DATABASE_URL"); dsn != "" {
		database, err = db.NewDBWithDriver("postgres", dsn)
		require.NoError(tb, err)
		_, err = database.Exec(`
			DROP TABLE IF EXISTS bench_orders;
			DROP TABLE IF EXISTS bench_customers;
			CREATE TABLE bench_customers (
				id BIGSERIAL PRIMARY KEY,
				name TEXT NOT NULL,
				email TEXT NOT NULL
			);
			CREATE TABLE bench_orders (
				id BIGSERIAL PRIMARY KEY,
				customer_id BIGINT NOT NULL REFERENCES bench_customers(id),
				status TEXT NOT NULL,
				total_cents BIGINT NOT NULL DEFAULT 0,
				notes TEXT NOT NULL DEFAULT '',
				created_at DOUBLE PRECISION NOT NULL DEFAULT 0
			);
			CREATE INDEX idx_bench_orders_status_id ON bench_orders (status, id);
		`)
		require.NoError(tb, err)
	} else {
		dbPath := filepath.Join(tb.TempDir(), "reference_workload.sqlite")
		database, err = db.NewDB(dbPath)
		require.NoError(tb, err)
		_, err = database.Exec(`
			CREATE TABLE bench_customers (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				name TEXT NOT NULL,
				email TEXT NOT NULL
			);
			CREATE TABLE bench_orders (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				customer_id INTEGER NOT NULL,
				status TEXT NOT NULL,
				total_cents INTEGER NOT NULL DEFAULT 0,
				notes TEXT NOT NULL DEFAULT '',
				created_at REAL NOT NULL DEFAULT 0
			);
			CREATE INDEX idx_bench_orders_status_id ON bench_orders (status, id);
		`)
		require.NoError(tb, err)
	}

	tb.Cleanup(func() {
		_ = database.Close()
	})

	ctx := context.Background()
	err = database.WithTx(ctx, func(tx *db.Tx) error {
		custStmt, err := tx.PrepareContext(ctx, "INSERT INTO bench_customers (name, email) VALUES ("+database.Dialect().Placeholder(1)+", "+database.Dialect().Placeholder(2)+")")
		if err != nil {
			return err
		}
		defer custStmt.Close()

		for i := 1; i <= customers; i++ {
			if _, err := custStmt.ExecContext(ctx, fmt.Sprintf("Customer %d", i), fmt.Sprintf("c%d@example.com", i)); err != nil {
				return err
			}
		}

		orderStmt, err := tx.PrepareContext(ctx, fmt.Sprintf(
			"INSERT INTO bench_orders (customer_id, status, total_cents, notes, created_at) VALUES (%s, %s, %s, %s, %s)",
			database.Dialect().Placeholder(1),
			database.Dialect().Placeholder(2),
			database.Dialect().Placeholder(3),
			database.Dialect().Placeholder(4),
			database.Dialect().Placeholder(5),
		))
		if err != nil {
			return err
		}
		defer orderStmt.Close()

		statuses := []string{"pending", "paid", "shipped", "delivered"}
		for i := 1; i <= orders; i++ {
			custID := ((i - 1) % customers) + 1
			status := statuses[i%len(statuses)]
			if _, err := orderStmt.ExecContext(ctx, custID, status, int64(1000+i), "seed", float64(i)); err != nil {
				return err
			}
		}
		return nil
	})
	require.NoError(tb, err)

	sqlDB, err := orm.GetSQLDB(database)
	require.NoError(tb, err)

	conn := &countingConn{
		database: database,
		tx:       &countingDBTX{inner: sqlDB},
	}
	return database, conn
}

func percentile95(samples []time.Duration) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	idx := int(float64(len(sorted)-1) * 0.95)
	return sorted[idx]
}

func BenchmarkReferenceWorkload_List(b *testing.B) {
	_, conn := openWorkloadDB(b, 100, 2000)
	ctx := context.Background()
	qs, err := orm.NewQuerySet[benchOrder]("bench_orders")
	require.NoError(b, err)
	qs = qs.SetDB(conn)
	statusField := orm.NewField[string]("status", "bench_orders")

	latencies := make([]time.Duration, 0, b.N)
	conn.tx.queries.Store(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		rows, err := qs.Filter(statusField.Eq("paid")).OrderBy("-id").Limit(50).Offset(0).All(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(rows) > 50 {
			b.Fatalf("expected bounded page <= 50, got %d", len(rows))
		}
		latencies = append(latencies, time.Since(start))
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(conn.tx.queries.Load())/float64(b.N), "queries/op")
		b.ReportMetric(float64(percentile95(latencies).Microseconds())/1000.0, "p95_ms")
	}
}

func BenchmarkReferenceWorkload_Detail(b *testing.B) {
	_, conn := openWorkloadDB(b, 100, 2000)
	ctx := context.Background()
	qs, err := orm.NewQuerySet[benchOrder]("bench_orders")
	require.NoError(b, err)
	qs = qs.SetDB(conn)
	idField := orm.NewField[int64]("id", "bench_orders")

	latencies := make([]time.Duration, 0, b.N)
	conn.tx.queries.Store(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		targetID := int64((i % 2000) + 1)
		start := time.Now()
		row, err := qs.Filter(idField.Eq(targetID)).First(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if row == nil {
			b.Fatalf("expected row %d", targetID)
		}
		latencies = append(latencies, time.Since(start))
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(conn.tx.queries.Load())/float64(b.N), "queries/op")
		b.ReportMetric(float64(percentile95(latencies).Microseconds())/1000.0, "p95_ms")
	}
}

func BenchmarkReferenceWorkload_CreateUpdate(b *testing.B) {
	database, conn := openWorkloadDB(b, 50, 200)
	ctx := context.Background()
	mgr, err := orm.NewManagerWithDB[benchOrder]("bench_orders", database)
	require.NoError(b, err)
	qs, err := orm.NewQuerySet[benchOrder]("bench_orders")
	require.NoError(b, err)
	qs = qs.SetDB(conn)
	idField := orm.NewField[int64]("id", "bench_orders")

	latencies := make([]time.Duration, 0, b.N)
	conn.tx.queries.Store(0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		order := &benchOrder{
			CustomerID: int64((i % 50) + 1),
			Status:     "pending",
			TotalCents: 2500,
			Notes:      "bench",
		}
		if err := mgr.Create(ctx, order); err != nil {
			b.Fatal(err)
		}
		if _, err := qs.Filter(idField.Eq(order.ID)).Update(ctx, orm.UpdateMap{"status": "paid"}); err != nil {
			b.Fatal(err)
		}
		latencies = append(latencies, time.Since(start))
	}
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(conn.tx.queries.Load())/float64(b.N), "queries/op")
		b.ReportMetric(float64(percentile95(latencies).Microseconds())/1000.0, "p95_ms")
	}
}

func BenchmarkReferenceWorkload_ConcurrentMixed(b *testing.B) {
	_, conn := openWorkloadDB(b, 100, 1000)
	ctx := context.Background()
	qs, err := orm.NewQuerySet[benchOrder]("bench_orders")
	require.NoError(b, err)
	qs = qs.SetDB(conn)
	statusField := orm.NewField[string]("status", "bench_orders")
	idField := orm.NewField[int64]("id", "bench_orders")

	var mu sync.Mutex
	var latencies []time.Duration
	var seq atomic.Int64
	conn.tx.queries.Store(0)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		localLatencies := make([]time.Duration, 0, 64)
		for pb.Next() {
			n := seq.Add(1)
			start := time.Now()
			switch n % 3 {
			case 0:
				rows, err := qs.Filter(statusField.Eq("paid")).OrderBy("-id").Limit(50).All(ctx)
				if err != nil {
					b.Error(err)
					return
				}
				if len(rows) > 50 {
					b.Errorf("unbounded list result: %d", len(rows))
					return
				}
			case 1:
				if _, err := qs.Filter(idField.Eq((n % 1000) + 1)).First(ctx); err != nil {
					b.Error(err)
					return
				}
			default:
				if _, err := qs.Filter(idField.Eq((n%1000)+1)).Update(ctx, orm.UpdateMap{"notes": "updated"}); err != nil {
					b.Error(err)
					return
				}
			}
			localLatencies = append(localLatencies, time.Since(start))
		}
		mu.Lock()
		latencies = append(latencies, localLatencies...)
		mu.Unlock()
	})
	b.StopTimer()
	if b.N > 0 {
		b.ReportMetric(float64(conn.tx.queries.Load())/float64(b.N), "queries/op")
		b.ReportMetric(float64(percentile95(latencies).Microseconds())/1000.0, "p95_ms")
	}
}

func TestReferenceWorkloadSmoke(t *testing.T) {
	database, conn := openWorkloadDB(t, 20, 200)
	ctx := context.Background()

	qs, err := orm.NewQuerySet[benchOrder]("bench_orders")
	require.NoError(t, err)
	qs = qs.SetDB(conn)

	mgr, err := orm.NewManagerWithDB[benchOrder]("bench_orders", database)
	require.NoError(t, err)

	statusField := orm.NewField[string]("status", "bench_orders")
	idField := orm.NewField[int64]("id", "bench_orders")

	var latencies []time.Duration

	// 1. Bounded list query (<= 50 rows)
	start := time.Now()
	page, err := qs.Filter(statusField.Eq("paid")).OrderBy("-id").Limit(50).Offset(0).All(ctx)
	require.NoError(t, err)
	latencies = append(latencies, time.Since(start))
	assert.LessOrEqual(t, len(page), 50)
	assert.NotEmpty(t, page)

	// 2. Detail query
	start = time.Now()
	detail, err := qs.Filter(idField.Eq(page[0].ID)).First(ctx)
	require.NoError(t, err)
	latencies = append(latencies, time.Since(start))
	require.NotNil(t, detail)
	assert.Equal(t, page[0].ID, detail.ID)

	// 3. Create + Update form-equivalent cycle
	start = time.Now()
	created := &benchOrder{
		CustomerID: 1,
		Status:     "pending",
		TotalCents: 4200,
		Notes:      "smoke",
	}
	require.NoError(t, mgr.Create(ctx, created))
	affected, err := qs.Filter(idField.Eq(created.ID)).Update(ctx, orm.UpdateMap{"status": "paid"})
	require.NoError(t, err)
	latencies = append(latencies, time.Since(start))
	assert.Equal(t, int64(1), affected)

	p95 := percentile95(latencies)
	assert.Less(t, p95, time.Second, "reference workload smoke p95 exceeded 1s")
	assert.Greater(t, conn.tx.queries.Load(), int64(0))
}
