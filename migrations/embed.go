// Package migrations embeds the SQL migration files, so the migrate command
// and the integration tests carry them without a file path.
//
// Each change has an up script and a down script. Name a new pair with the
// next number, for example 000003_add_lessons.up.sql and
// 000003_add_lessons.down.sql.
package migrations

import "embed"

// FS holds every .sql file in this directory.
//
//go:embed *.sql
var FS embed.FS
