# Ecommerce setup

Follow [README.md](README.md#run-locally) for the current SQLite and PostgreSQL setup, migration, admin login, server, and UI test commands.

The default configuration uses SQLite. PostgreSQL requires an existing database and the `GOSAZ_DATABASE_*` connection settings. The example's admin login comes from `admin.username` and `admin.password` in `config/config.yaml` or their environment overrides. `saz createsuperuser` creates a user for Gosaz's separate identity system and is not needed for this example's admin UI.
