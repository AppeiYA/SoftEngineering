package integration_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	pgadapter "github.com/seplatform/backend/internal/adapters/outbound/postgres"
	"github.com/seplatform/backend/migrations"
)

type testDatabase struct {
	pool      *pgxpool.Pool
	container *postgres.PostgresContainer
	dsn       string
}

var testDBState *testDatabase

func TestMain(m *testing.M) {
	// The local execution environment may not have external network access to
	// pull auxiliary images. Reuse local images and disable Ryuk; explicit
	// container termination is still performed below.
	_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := dockerAvailable(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration tests skipped: Docker is not available: %v\n", err)
		if os.Getenv("REQUIRE_DOCKER_TESTS") == "1" {
			fmt.Fprintln(os.Stderr, "REQUIRE_DOCKER_TESTS=1 is set, so the suite fails instead of skipping")
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "start Docker and run: go test ./tests/integration -count=1")
		os.Exit(0)
	}

	db, err := setupTestDatabase(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration tests: %v\n", err)
		fmt.Fprintf(os.Stderr, "postgres integration tests require Docker and a local postgres:16-alpine image\n")
		os.Exit(1)
	}
	testDBState = db

	code := m.Run()

	if err := db.close(); err != nil {
		fmt.Fprintf(os.Stderr, "postgres integration tests cleanup: %v\n", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

// dockerAvailable checks that the Docker daemon answers. The integration suite
// skips when Docker is missing, unless REQUIRE_DOCKER_TESTS=1 asks for a failure.
func dockerAvailable(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("docker provider check failed: %v", r)
		}
	}()
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	provider, err := testcontainers.NewDockerProvider()
	if err != nil {
		return err
	}
	return provider.Health(checkCtx)
}

func setupTestDatabase(ctx context.Context) (*testDatabase, error) {
	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("seplatform_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, fmt.Errorf("start postgres container (is Docker running?): %w", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = terminateContainer(ctx, container)
		return nil, fmt.Errorf("get postgres connection string: %w", err)
	}

	if err := runMigrations(dsn); err != nil {
		_ = terminateContainer(ctx, container)
		return nil, fmt.Errorf("apply migrations: %w", err)
	}

	pool, err := pgadapter.OpenPool(ctx, dsn, 5, 1, 10*time.Second)
	if err != nil {
		_ = terminateContainer(ctx, container)
		return nil, fmt.Errorf("open postgres pool: %w", err)
	}

	return &testDatabase{pool: pool, container: container, dsn: dsn}, nil
}

func (db *testDatabase) close() error {
	if db == nil {
		return nil
	}
	if db.pool != nil {
		db.pool.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return terminateContainer(ctx, db.container)
}

func terminateContainer(ctx context.Context, container *postgres.PostgresContainer) error {
	if container == nil {
		return nil
	}
	return container.Terminate(ctx)
}

func runMigrations(dsn string) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("read embedded migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, migrateURL(dsn))
	if err != nil {
		return fmt.Errorf("open migrations: %w", err)
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}

func migrateURL(url string) string {
	switch {
	case len(url) >= len("postgres://") && url[:len("postgres://")] == "postgres://":
		return "pgx5://" + url[len("postgres://"):]
	case len(url) >= len("postgresql://") && url[:len("postgresql://")] == "postgresql://":
		return "pgx5://" + url[len("postgresql://"):]
	default:
		return url
	}
}

// testOwnerID is the default course owner in the integration tests. Every
// test database starts with this user, so course rows can always reference a
// real user through the owner foreign key.
const testOwnerID = "test-owner"

func resetDatabase(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return fmt.Errorf("test database pool is not initialized")
	}
	_, err := pool.Exec(ctx, "TRUNCATE ai_usage_events, user_roles, users, jobs, source_analysis_evidence, source_analysis_findings, source_analysis_extractions, source_analyses, source_extraction_segments, source_extractions, reference_source_assets, reference_sources, content_blocks, lesson_sections, learning_objectives, lesson_versions, lessons, course_chapters, courses CASCADE")
	if err != nil {
		return fmt.Errorf("truncate test tables: %w", err)
	}
	return nil
}

// seedTestUser inserts one active test user with the given roles. It is used
// by the default owner setup and by ownership tests that need other users.
func seedTestUser(ctx context.Context, pool *pgxpool.Pool, id string, roles ...string) error {
	now := time.Now().UTC()
	_, err := pool.Exec(ctx, `
INSERT INTO users (id, provider, subject, email, display_name, status, created_at, updated_at)
VALUES ($1, 'test', $1, '', $1, 'active', $2, $2)`, id, now)
	if err != nil {
		return fmt.Errorf("insert test user %q: %w", id, err)
	}
	for _, role := range roles {
		if _, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, role) VALUES ($1, $2)`, id, role); err != nil {
			return fmt.Errorf("insert role %q of test user %q: %w", role, id, err)
		}
	}
	return nil
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testDBState == nil || testDBState.pool == nil {
		t.Fatalf("test database is not initialized")
	}
	ctx := context.Background()
	if err := resetDatabase(ctx, testDBState.pool); err != nil {
		t.Fatalf("reset test database: %v", err)
	}
	if err := seedTestUser(ctx, testDBState.pool, testOwnerID, "student", "author"); err != nil {
		t.Fatalf("seed default test owner: %v", err)
	}
	return testDBState.pool
}

func TestMigrationsUpAndDown(t *testing.T) {
	if testDBState == nil {
		t.Fatalf("test database is not initialized")
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, migrateURL(testDBState.dsn))
	if err != nil {
		t.Fatalf("open migrations: %v", err)
	}
	defer func() { _, _ = m.Close() }()

	// Down then up to prove both directions work (requisition-system style check).
	if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate down: %v", err)
	}

	ctx := context.Background()
	var lessonTable string
	err = testDBState.pool.QueryRow(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name='lessons'`).Scan(&lessonTable)
	if err == nil {
		t.Fatalf("lessons table should not exist after down migration")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("check lessons table after down: %v", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("migrate up: %v", err)
	}

	for _, table := range []string{"courses", "course_chapters", "lessons", "lesson_versions", "learning_objectives", "lesson_sections", "content_blocks", "reference_sources", "reference_source_assets", "source_extractions", "source_extraction_segments", "jobs"} {
		var name string
		if err := testDBState.pool.QueryRow(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name=$1`, table).Scan(&name); err != nil {
			t.Fatalf("table %s missing after migrations up: %v", table, err)
		}
	}
}
