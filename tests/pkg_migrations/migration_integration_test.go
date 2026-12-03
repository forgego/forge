package migrations

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate"
	"github.com/gosaz-dev/gosaz/tests/testhelpers"
)

// TestMigrationApplySQLite tests migrations against SQLite using the migration system
func TestMigrationApplySQLite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	for key, value := range map[string]string{
		"DRIVER": "sqlite",
		"NAME":   dbPath,
	} {
		t.Setenv("GOSAZ_DATABASE_"+key, value)
	}

	// Create temporary directories
	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "sqlite_migration_")
	defer cleanupTemp()
	modelsDir := filepath.Join(tempDir, "models")
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create User model
	userModel := `package models

import "github.com/gosaz-dev/gosaz/schema"

type User struct {
	schema.BaseSchema
}

func (User) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64("id").Primary().AutoIncrement().Build(),
		schema.String("username").Required().MaxLength(150).Unique().Build(),
		schema.String("email").Required().MaxLength(255).Unique().Build(),
		schema.Bool("is_active").Default(true).Build(),
		schema.DateTime("created_at").Build(),
	}
}

func (User) Meta() schema.Meta {
	return schema.Meta{TableName: "users"}
}

func (User) Relations() []schema.Relation {
	return []schema.Relation{}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "user.go"), []byte(userModel), 0644))

	// Create Post model with FK
	postModel := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Post struct {
	schema.BaseSchema
}

func (Post) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64("id").Primary().AutoIncrement().Build(),
		schema.String("title").Required().MaxLength(200).Build(),
		schema.Text("content").Build(),
		schema.Int64("user_id").Required().Build(),
		schema.DateTime("created_at").Build(),
	}
}

func (Post) Meta() schema.Meta {
	return schema.Meta{TableName: "posts"}
}

func (Post) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKey("user_id", "User").OnDelete("CASCADE").Build(),
	}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "post.go"), []byte(postModel), 0644))

	// Generate migrations using the migration system
	gen, err := migrate.NewGenerator(modelsDir, migrationsDir)
	require.NoError(t, err)

	err = gen.GenerateMigrations("create_users_and_posts")
	require.NoError(t, err)

	// Apply migrations using the migration runner
	database, err := db.NewDB(dbPath)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Assert version, clean state, and tables exist
	version, dirty, err := runner.Version(ctx)
	require.NoError(t, err)
	require.Equal(t, uint(1), version)
	require.False(t, dirty)

	testhelpers.AssertTableExists(ctx, t, database.DB, "sqlite", "users")
	testhelpers.AssertTableExists(ctx, t, database.DB, "sqlite", "posts")
}

// TestMigrationApplyPostgres tests migrations against Postgres using the migration system
func TestMigrationApplyPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	opts := testhelpers.PostgresOpts{
		UseDirect: true,
		Host:      "127.0.0.1",
		Port:      "5432",
		User:      "postgres",
		Password:  "123",
		DBName:    fmt.Sprintf("test_%s_%d", t.Name(), time.Now().UnixNano()),
	}
	postgresDB, dsn, cleanup, err := testhelpers.StartPostgresContainer(ctx, opts)
	if err != nil {
		testhelpers.SkipOrFailNoDB(t, "Postgres unavailable: %v", err)
	}
	defer cleanup()
	defer postgresDB.Close()

	// Create temporary directories
	tempDir, cleanupTemp := testhelpers.TempDirInTests(t, "postgres_migration_")
	defer cleanupTemp()
	modelsDir := filepath.Join(tempDir, "models")
	migrationsDir := filepath.Join(tempDir, "migrations")
	require.NoError(t, os.MkdirAll(modelsDir, 0755))
	require.NoError(t, os.MkdirAll(migrationsDir, 0755))

	// Create User model
	userModel := `package models

import "github.com/gosaz-dev/gosaz/schema"

type User struct {
	schema.BaseSchema
}

func (User) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64("id").Primary().AutoIncrement().Build(),
		schema.String("username").Required().MaxLength(150).Unique().Build(),
		schema.String("email").Required().MaxLength(255).Unique().Build(),
		schema.Bool("is_active").Default(true).Build(),
		schema.DateTime("created_at").Build(),
	}
}

func (User) Meta() schema.Meta {
	return schema.Meta{TableName: "users"}
}

func (User) Relations() []schema.Relation {
	return []schema.Relation{}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "user.go"), []byte(userModel), 0644))

	// Create Post model with FK
	postModel := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Post struct {
	schema.BaseSchema
}

func (Post) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64("id").Primary().AutoIncrement().Build(),
		schema.String("title").Required().MaxLength(200).Build(),
		schema.Text("content").Build(),
		schema.Int64("user_id").Required().Build(),
		schema.DateTime("created_at").Build(),
	}
}

func (Post) Meta() schema.Meta {
	return schema.Meta{TableName: "posts"}
}

func (Post) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKey("user_id", "User").OnDelete("CASCADE").Build(),
	}
}
`
	require.NoError(t, os.WriteFile(filepath.Join(modelsDir, "post.go"), []byte(postModel), 0644))

	// Generate migrations using the migration system
	gen, err := migrate.NewGenerator(modelsDir, migrationsDir)
	require.NoError(t, err)

	err = gen.GenerateMigrations("create_users_and_posts")
	require.NoError(t, err)

	// Apply migrations using the migration runner
	database, err := db.NewDB(dsn)
	require.NoError(t, err)
	defer database.Close()

	runner, err := testhelpers.NewMigrationRunner(database, migrationsDir)
	require.NoError(t, err)
	defer runner.Close()

	err = runner.Migrate(ctx)
	require.NoError(t, err)

	// Verify tables and FK
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "users")
	testhelpers.AssertTableExists(ctx, t, postgresDB, "postgres", "posts")
	testhelpers.AssertForeignKeyExists(ctx, t, postgresDB, "postgres", "posts", "user_id")

	// Test: FK constraint on delete
	insertUserSQL := `INSERT INTO users (username, email) VALUES ('testuser', 'test@example.com')`
	testhelpers.RunSQLExpectSuccess(ctx, t, postgresDB, insertUserSQL)

	insertPostSQL := `INSERT INTO posts (title, user_id) VALUES ('Test Post', 1)`
	testhelpers.RunSQLExpectSuccess(ctx, t, postgresDB, insertPostSQL)

	// Verify rows exist
	testhelpers.AssertRowCount(ctx, t, postgresDB, "users", 1)
	testhelpers.AssertRowCount(ctx, t, postgresDB, "posts", 1)

	// Delete user and verify cascade
	deleteUserSQL := `DELETE FROM users WHERE id = 1`
	testhelpers.RunSQLExpectSuccess(ctx, t, postgresDB, deleteUserSQL)

	// Posts should be deleted due to CASCADE
	testhelpers.AssertRowCount(ctx, t, postgresDB, "posts", 0)
}
