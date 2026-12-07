//go:build !sinsqlite

package main

// Driver de SQLite escrito en Go (no necesita compilador de C). Se instala con:
//
//	go get modernc.org/sqlite
import _ "modernc.org/sqlite"
