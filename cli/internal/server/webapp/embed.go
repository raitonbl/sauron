package webapp

import "embed"

// all: keeps static/.gitkeep, so the package builds before the bundle exists.
//
//go:embed all:static
var embedded embed.FS
