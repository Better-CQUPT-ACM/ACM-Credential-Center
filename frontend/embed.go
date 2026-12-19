package frontend

import "embed"

// Files contains the production Vite build.
//
//go:embed dist/index.html dist/assets/*
var Files embed.FS
