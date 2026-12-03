package testutils

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/forgego/forge/config"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/identity/migrations"
	"github.com/forgego/forge/internal/embeddedmigrate"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

var testDBCounter uint64

func generateTestDBName() string {
	seq := atomic.AddUint64(&testDBCounter, 1)
	return fmt.Sprintf("test_identity_%d_%d_%d", os.Getpid(), time.Now().UnixNano(), seq)
}

func isDuplicateDatabaseError(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "42P04"
}

func createTestDatabase(ctx context.Context, defaultDB *sql.DB) (string, error) {
	const maxAttempts = 5

	for attempt := 0; attempt < maxAttempts; attempt++ {
		dbName := generateTestDBName()
		// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query, go.lang.security.audit.database.string-formatted-query
		query := fmt.Sprintf("CREATE DATABASE %s", pq.QuoteIdentifier(dbName))
		if _, err := defaultDB.ExecContext(ctx, query); err != nil {
			if isDuplicateDatabaseError(err) {
				continue
			}
			return "", err
		}
		return dbName, nil
	}

	return "", fmt.Errorf("failed to create unique test database after %d attempts", maxAttempts)
}

// SetupTestDB creates a Postgres database for testing
func SetupTestDB(t *testing.T) *db.DB {
	// Use the same connection options for administration and the per-test database.
	defaultDSN := testDatabaseURL("postgres://postgres:123@127.0.0.1:5432/postgres?sslmode=disable")
	defaultDB, err := sql.Open("postgres", defaultDSN)
	if err != nil {
		skipOrFailNoDB(t, "PostgreSQL not available: %v. Skipping identity DB tests.", err)
		return nil
	}
	defer defaultDB.Close()
	if err := defaultDB.Ping(); err != nil {
		skipOrFailNoDB(t, "PostgreSQL not available: %v. Skipping identity DB tests.", err)
		return nil
	}

	// Create a unique database (retrying if a name collision occurs under parallel test startup)
	dbName, err := createTestDatabase(context.Background(), defaultDB)
	require.NoError(t, err)

	// Connect to test DB
	dsn, err := databaseDSN(defaultDSN, dbName)
	require.NoError(t, err)
	sqlDB, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		skipOrFailNoDB(t, "PostgreSQL not available: %v. Skipping identity DB tests.", err)
		return nil
	}

	testDB := &db.DB{DB: sqlDB, Driver: "postgres"}

	// Apply the embedded identity migrations (using identity/migrations directly
	// to avoid a Go test import cycle with identity subpackages).
	err = embeddedmigrate.Migrate(context.Background(), testDB, embeddedmigrate.Set{
		Name:        "identity",
		FS:          migrations.FS,
		Table:       migrations.Table,
		LegacyTable: migrations.LegacyTable,
	})
	require.NoError(t, err)

	// Register cleanup
	t.Cleanup(func() {
		testDB.Close()
		// Reconnect to default to drop
		cleanupDB, err := sql.Open("postgres", defaultDSN)
		if err != nil {
			return
		}
		defer cleanupDB.Close()
		// Use WITH (FORCE) to drop even if connections remain.
		// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query, go.lang.security.audit.database.string-formatted-query
		query := fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pq.QuoteIdentifier(dbName))
		_, _ = cleanupDB.ExecContext(context.Background(), query)
	})

	return testDB
}

func testDatabaseURL(defaultURL string) string {
	if u := config.Getenv("TEST_DATABASE_URL"); u != "" {
		return u
	}
	return defaultURL
}

func requireDB() bool {
	return config.Getenv("REQUIRE_DB") == "1"
}

func dbUnavailableAction() string {
	if requireDB() {
		return "fatal"
	}
	return "skip"
}

func skipOrFailNoDB(t testing.TB, format string, args ...any) {
	t.Helper()
	msg := fmt.Sprintf(format, args...)
	if requireDB() {
		t.Fatalf("%s (GOSAZ_REQUIRE_DB=1 is set)", msg)
	}
	t.Skipf("%s (set GOSAZ_REQUIRE_DB=1 to turn into failure)", msg)
}

// databaseDSN changes only the database path, preserving URL credentials and query.
func databaseDSN(baseURL, dbName string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	u.Path = "/" + dbName
	u.RawPath = ""
	return u.String(), nil
}
