# Migration dialects

The migration runner selects `migrations/<dialect>/` when present and falls
back to the canonical PostgreSQL migration set. MySQL and SQLite adapter builds
should provide their dialect-specific files here; schema semantics remain the
same and UUIDs/JSON/blob columns must preserve the application contracts.
