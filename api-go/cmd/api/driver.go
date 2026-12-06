//go:build !nodriver

package main

// Registers the pure-Go SQLite driver under the name "sqlite".
import _ "modernc.org/sqlite"
