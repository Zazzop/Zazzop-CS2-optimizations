// Package engine embeds the PowerShell engine, so that cs2opt.exe stays one
// file. internal/engine unpacks and runs it.
package engine

import "embed"

// Files holds everything the engine needs at run time: no tests, no docs, no
// installer. The files are embedded with the line endings of the working copy
// (.gitattributes fixes those), so a release and a local build are the same.
//
//go:embed src modules profiles scripts VERSION
var Files embed.FS
