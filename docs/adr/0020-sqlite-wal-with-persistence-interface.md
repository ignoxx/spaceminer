# SQLite WAL behind a persistence interface

The MVP uses SQLite in WAL mode on the same host as the game server, with a single persistence writer coordinating durable transactions. It uses Go's standard `database/sql` API with the pure-Go `modernc.org/sqlite` driver, avoiding CGO toolchain requirements. Game logic depends on repository/service interfaces rather than SQLite APIs, keeping the option to move to PostgreSQL if deployment grows beyond one host or write concurrency outgrows SQLite.

Schema changes use forward-only numbered SQL migrations, recorded in a `schema_migrations` table and applied before the single server accepts players. The MVP deliberately avoids an ORM, migration service, and down-migrations; a migration failure prevents startup rather than risking an unknown schema.
