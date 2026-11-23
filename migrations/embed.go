// Package migrations embeds the forward-only SQL migrations for each database
// role. Files are named NNNN_name.sql and numbered from 0001 without gaps.
// Each role's set is self-contained: the shared tables appear in both, and
// core/store tests check that the two copies stay identical.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed server/*.sql
var serverFS embed.FS

//go:embed client/*.sql
var clientFS embed.FS

// Server returns the server migrations.
func Server() fs.FS { return sub(serverFS, "server") }

// Client returns the client migrations.
func Client() fs.FS { return sub(clientFS, "client") }

func sub(f embed.FS, dir string) fs.FS {
	s, err := fs.Sub(f, dir)
	if err != nil {
		panic(err) // dir is a compile-time constant matched by the embed pattern
	}
	return s
}
