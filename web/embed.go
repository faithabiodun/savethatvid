package web

import "embed"

// FS embeds HTML templates and static assets into the compiled binary.
//
//go:embed templates/*.html static/*
var FS embed.FS
