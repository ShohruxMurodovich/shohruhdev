// Package migrations embeds the SQL migration files into the binary.
//
// Embedding rather than reading from disk means the migrate binary is
// self-contained: the container image carries no migrations directory, and there
// is no way for the SQL on disk to drift from the SQL the binary will apply.
package migrations

import "embed"

// FS holds every .sql migration, applied in filename order by goose.
//
//go:embed *.sql
var FS embed.FS
