package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/identity/service"
	"github.com/gosaz-dev/gosaz/stores/storestest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func forEachBackend(t *testing.T, fn func(t *testing.T, backend storestest.Backend)) {
	for _, backend := range storestest.Backends() {
		t.Run(backend.Name, func(t *testing.T) { fn(t, backend) })
	}
}

func TestMigrate_CreatesTablesIdempotentlyAndTracksVersion(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend storestest.Backend) {
		ctx := context.Background()
		database := storestest.Open(t, backend.Driver, backend.NewDSN(t))

		err := identity.CheckMigrated(ctx, database)
		require.ErrorIs(t, err, identity.ErrNotMigrated)

		require.NoError(t, identity.Migrate(ctx, database))
		require.NoError(t, identity.Migrate(ctx, database), "a second run is a no-op")
		require.NoError(t, identity.CheckMigrated(ctx, database))
		require.NoError(t, database.PingContext(ctx), "migrating must not close the shared database")

		version, dirty, err := identity.Version(ctx, database)
		require.NoError(t, err)
		latest, err := identity.LatestVersion(database.Driver)
		require.NoError(t, err)
		assert.Equal(t, latest, version)
		assert.False(t, dirty)

		tables := []string{
			"users",
			"user_sessions",
			"permissions",
			"groups",
			"user_permissions",
			"user_groups",
			"group_permissions",
			"email_verification_tokens",
			"password_reset_tokens",
			identity.MigrationsTable,
		}
		for _, table := range tables {
			var count int
			require.NoError(t, database.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count), table)
		}

		// Application and framework migration tables are untouched.
		for _, other := range []string{"schema_migrations", "gosaz_framework_migrations"} {
			query := "SELECT count(*) FROM information_schema.tables WHERE table_name = $1 AND table_schema = current_schema()"
			if backend.Driver == "sqlite3" {
				query = "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = $1"
			}
			var count int
			require.NoError(t, database.QueryRowContext(ctx, query, other).Scan(&count), other)
			assert.Zero(t, count, "%s should not be created by identity.Migrate", other)
		}
	})
}

func TestMigrate_EndToEndIdentitySystem(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend storestest.Backend) {
		ctx := context.Background()
		database := storestest.Open(t, backend.Driver, backend.NewDSN(t))
		require.NoError(t, identity.Migrate(ctx, database))

		idSys, err := identity.SetupIdentitySystem(database, nil)
		require.NoError(t, err)

		// 1. Create and retrieve a user.
		user, err := idSys.UserService.Register(ctx, &service.RegisterRequest{
			Username: "alice",
			Email:    "alice@example.com",
			Password: "StrongPassword123!",
		})
		require.NoError(t, err)
		require.NotZero(t, user.ID)

		loaded, err := idSys.UserRepo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		assert.Equal(t, "alice", loaded.Username)
		assert.Equal(t, "alice@example.com", loaded.Email)
		assert.True(t, loaded.IsActive)

		// 2. Create and retrieve a session.
		sess, err := idSys.AuthService.CreateSession(ctx, user.ID, &service.CreateSessionRequest{
			IPAddress:  "127.0.0.1",
			UserAgent:  "identity-test",
			RememberMe: true,
		})
		require.NoError(t, err)
		require.NotEmpty(t, sess.SessionKey)

		loadedSess, err := idSys.AuthService.GetSession(ctx, sess.SessionKey)
		require.NoError(t, err)
		assert.Equal(t, user.ID, loadedSess.UserID)
		assert.Equal(t, sess.SessionKey, loadedSess.SessionKey)
		assert.True(t, loadedSess.IsRememberMe)

		// 3. Create a permission, assign it to the user, and check it.
		var permID int64
		err = database.QueryRowContext(
			ctx,
			`INSERT INTO permissions (name, codename, content_type, app_label) VALUES ($1, $2, $3, $4) RETURNING id`,
			"Can publish posts", "publish_post", "post", "blog",
		).Scan(&permID)
		require.NoError(t, err)
		require.NotZero(t, permID)

		require.NoError(t, idSys.PermissionService.AssignPermission(ctx, user.ID, "publish_post"))

		hasPerm, err := idSys.PermissionService.CheckPermission(ctx, user.ID, "publish_post")
		require.NoError(t, err)
		assert.True(t, hasPerm)

		hasOther, err := idSys.PermissionService.CheckPermission(ctx, user.ID, "delete_post")
		require.NoError(t, err)
		assert.False(t, hasOther)

		// 4. Create a group and assign user + permission via group.
		group := &models.Group{Name: "editors", Description: "Blog editors"}
		require.NoError(t, idSys.GroupRepo.Create(ctx, group))
		require.NotZero(t, group.ID)
		require.NoError(t, idSys.GroupRepo.AddUser(ctx, group.ID, user.ID))
		require.NoError(t, idSys.GroupRepo.AddPermission(ctx, group.ID, permID))

		groups, err := idSys.GroupRepo.GetByUserID(ctx, user.ID)
		require.NoError(t, err)
		require.Len(t, groups, 1)
		assert.Equal(t, "editors", groups[0].Name)

		// 5. Email verification token round-trip.
		token, err := idSys.UserService.CreateEmailVerificationToken(ctx, user.ID, user.Email)
		require.NoError(t, err)
		require.NoError(t, idSys.UserService.VerifyEmail(ctx, token.Token))

		verified, err := idSys.UserRepo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		assert.True(t, verified.EmailVerified)
		assert.NotNil(t, verified.EmailVerifiedAt)
	})
}

func TestMigrate_RejectsNilAndUnsupportedDriver(t *testing.T) {
	ctx := context.Background()

	err := identity.CheckMigrated(ctx, nil)
	assert.Error(t, err)
	assert.False(t, errors.Is(err, identity.ErrNotMigrated))

	assert.Error(t, identity.Migrate(ctx, nil))
	_, _, err = identity.Version(ctx, nil)
	assert.Error(t, err)

	_, err = identity.LatestVersion("mysql")
	assert.Error(t, err)
}
