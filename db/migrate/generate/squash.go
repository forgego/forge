package generate

import gosazerrors "github.com/gosaz-dev/gosaz/errors"

// Squasher squashes multiple migrations into a single migration
type Squasher struct {
	migrationsDir string
}

// NewSquasher creates a new migration squasher
func NewSquasher(migrationsDir string) *Squasher {
	return &Squasher{
		migrationsDir: migrationsDir,
	}
}

// SquashMigrations squashes migrations from startVersion to endVersion into a single migration
func (s *Squasher) SquashMigrations(startVersion, endVersion, newName string) error {
	return gosazerrors.NewNotImplementedError("migrations squash")
}
