package web

import "embed"

// Assets contains the dashboard files served by the Go backend.
//
//go:embed index.html css js
var Assets embed.FS
