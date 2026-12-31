// Package configs embeds the config library: ready CS2 settings with their
// sources, and the list of settings a config may contain.
package configs

import "embed"

// CS2 holds cs2/manifest.json, cs2/convars.json and the .cfg files.
//
//go:embed cs2
var CS2 embed.FS
