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

Migrations do not run when the API starts. Run them as their own step, before
the new binary serves traffic.

The PostgreSQL integration tests in `internal/adapters/outbound/postgres`
also apply these files. Set `TEST_DATABASE_URL` to a database that may be
emptied:

```
TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/seplatform_test?sslmode=disable' \
  go test ./internal/adapters/outbound/postgres -count=1
```

Without `TEST_DATABASE_URL` those tests are skipped.
