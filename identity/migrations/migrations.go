package migrations

import "embed"

// Table records which built-in identity migrations are applied.
const Table = "gosaz_identity_migrations"

// LegacyTable is the pre-Gosaz identity migration ledger name.
const LegacyTable = "forge_identity_migrations"

// FS embeds the per-driver SQL migrations for the built-in identity tables.
//
//go:embed postgres sqlite3
var FS embed.FS
