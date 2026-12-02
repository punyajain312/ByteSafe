// Package migrations embeds the SQL files into the server binary, so a
// deployed server can bring its own database schema up to date at startup.
package migrations

import "embed"

//go:embed *.up.sql
var FS embed.FS
