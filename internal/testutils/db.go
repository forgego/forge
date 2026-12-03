package testutils

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"

	"github.com/forgego/forge/config"
	"github.com/lib/pq"
)

// postgresURL builds a postgres:// connection URL with every component
// escaped, so a user, password or database name containing spaces, quotes
// or other special characters stays intact. (testutils cannot import the db
// package's keyword DSN helper: db's own tests import testutils.)
func postgresURL(host string, port int, user, password, dbname string) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
		Path:     "/" + dbname,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

// SetupTestDB creates a connection to the test PostgreSQL database
func SetupTestDB(t *testing.T) *sql.DB {
	// Connection details
	user := "postgres"
	password := "123"
	host := "localhost"
	port := 5432
	dbname := "forge_test"

	// Allow overriding via env vars
	if u := os.Getenv("DB_USER"); u != "" {
		user = u
	}
	if p := os.Getenv("DB_PASSWORD"); p != "" {
		password = p
	}
	if h := os.Getenv("DB_HOST"); h != "" {
		host = h
	}
	if n := os.Getenv("DB_NAME"); n != "" {
		dbname = n
	}

	dsn := testDatabaseURL(postgresURL(host, port, user, password, dbname))

	if config.Getenv("TEST_DATABASE_URL") == "" {
		// Open connection to 'postgres' db to check/create 'forge_test'
		defaultDSN := postgresURL(host, port, user, password, "postgres")
		defaultDB, err := sql.Open("postgres", defaultDSN)
		if err == nil {
			defer defaultDB.Close()
			var exists bool
			err = defaultDB.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", dbname).Scan(&exists)
			if err == nil && !exists {
				// Identifier is quoted: DDL names cannot be query parameters.
				// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query, go.lang.security.audit.database.string-formatted-query
				_, err = defaultDB.Exec("CREATE DATABASE " + pq.QuoteIdentifier(dbname))
				if err != nil {
					t.Logf("Failed to create database %s: %v", dbname, err)
				}
			}
		}
	}

	// Open connection
	sqlDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("Failed to open database connection: %v", err)
	}

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		skipOrFailNoDB(t, "PostgreSQL not available: %v. Skipping integration DB tests.", err)
	}

	// Clean up database
	CleanupDB(t, sqlDB)

	return sqlDB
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

// CleanupDB truncates all tables in the database
func CleanupDB(t *testing.T, database *sql.DB) {
	rows, err := database.Query(`
		SELECT tablename 
		FROM pg_tables 
		WHERE schemaname = 'public' 
		AND tablename NOT IN ('gosaz_migrations', 'gosaz_migrations_meta', 'forge_migrations', 'forge_migrations_meta')
	`)
	if err != nil {
		t.Fatalf("Failed to list tables: %v", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatalf("Failed to scan table name: %v", err)
		}
		tables = append(tables, table)
	}

	for _, table := range tables {
		// Table names come from information_schema (not user input) and are
		// quoted; TRUNCATE takes no row parameters.
		// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query, go.lang.security.audit.database.string-formatted-query
		_, err := database.Exec(fmt.Sprintf("TRUNCATE TABLE %s CASCADE", pq.QuoteIdentifier(table)))
		if err != nil {
			t.Logf("Failed to truncate table %s: %v", table, err)
		}
	}
}
