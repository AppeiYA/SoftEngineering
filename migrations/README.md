# Migrations

Database migrations live here. Use one file per change and name it with a
sequence number and a short description:

```
000001_create_courses.up.sql
000001_create_courses.down.sql
000002_create_course_chapters.up.sql
000002_create_course_chapters.down.sql
```

Every change needs both directions. The down script of a change may run only
after the down scripts of the changes that came after it, so drop child tables
before their parents.

The files are embedded in the binary by `embed.go`, so the migrate command and
the integration tests do not need a file path.

Apply and revert them with the migrate command:

```
export DATABASE_URL='postgres://postgres:postgres@localhost:5432/seplatform?sslmode=disable'
go run ./cmd/migrate up
go run ./cmd/migrate version
go run ./cmd/migrate down 1
```

Migrations do not run when the API or the worker starts. Run them as their own
step, before the new binary serves traffic. The worker command
(`go run ./cmd/worker`) needs the same `DATABASE_URL` and `FILE_STORAGE_DIR` as
the api command.

The PostgreSQL integration tests in `tests/integration` also apply these
files. The suite starts `postgres:16-alpine` with Testcontainers, so Docker
must be running. It does not use `TEST_DATABASE_URL` or an external database.

```
go test ./tests/integration -count=1
```

The first run pulls the `postgres:16-alpine` image. When Docker is not
available, the suite prints a clear skip message and exits 0, so
`go test ./...` works on a machine without Docker. Set
`REQUIRE_DOCKER_TESTS=1` to fail the run instead of skipping (CI does this).

Unit tests under `internal/...` and `migrations/...` do not need Docker:

```
go test ./internal/... ./migrations/... -count=1
```
