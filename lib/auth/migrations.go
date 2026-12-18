package auth

import "embed"

// Migrations holds the auth schema as goose SQL files. They are append-only:
// once a project has applied a file, changing it silently breaks existing
// databases. New tables and columns get a new numbered file.
//
//go:embed migrations/*.sql
var Migrations embed.FS
