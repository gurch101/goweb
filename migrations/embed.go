package migrations

import "embed"

// Files contains the versioned SQL migrations compiled into the binary.
//
//go:embed *.sql
var Files embed.FS
