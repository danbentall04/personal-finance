// Package migrations embeds the SQL migrations, so programs that run them don't
// need the files on disk.
package migrations

import "embed"

// FS contains the Goose migrations.
//
//go:embed *.sql
var FS embed.FS
