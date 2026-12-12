// Command migrate applies and reverts the SQL migrations of this repository.
//
// Usage:
//
//	migrate up          apply every pending migration
//	migrate down 1      revert the last migration
//	migrate version     print the current version and its dirty flag
//
// It reads DATABASE_URL from the environment. The SQL files are embedded in
// the binary, so no file path is needed at runtime.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	m, err := open(cfg.Database.URL)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = m.Close()
	}()

	command := "up"
	if len(args) > 0 {
		command = args[0]
	}

	switch command {
	case "up":
		err = m.Up()
	case "down":
		if len(args) < 2 {
			return errors.New("down needs a number of steps, for example: migrate down 1")
		}
		steps, convErr := strconv.Atoi(args[1])
		if convErr != nil || steps < 1 {
			return fmt.Errorf("down needs a positive step count, got %q", args[1])
		}
		err = m.Steps(-steps)
	case "version":
		return printVersion(m)
	default:
		return fmt.Errorf("unknown command %q: use up, down N or version", command)
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return nil
}

func printVersion(m *migrate.Migrate) error {
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("version: none")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("version: %d dirty: %t\n", version, dirty)
	return nil
}

func open(databaseURL string) (*migrate.Migrate, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}

	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	m, err := migrate.NewWithSourceInstance("iofs", source, migrateURL(databaseURL))
	if err != nil {
		return nil, fmt.Errorf("open migrations: %w", err)
	}
	return m, nil
}

// migrateURL points the migration driver at the pgx5 URL scheme. A plain
// postgres:// URL keeps the same host, database and options.
func migrateURL(databaseURL string) string {
	switch {
	case strings.HasPrefix(databaseURL, "postgres://"):
		return "pgx5://" + strings.TrimPrefix(databaseURL, "postgres://")
	case strings.HasPrefix(databaseURL, "postgresql://"):
		return "pgx5://" + strings.TrimPrefix(databaseURL, "postgresql://")
	default:
		return databaseURL
	}
}
