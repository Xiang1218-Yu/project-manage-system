package web

import "embed"

// Files contains the browser UI shipped with the Go binary.
//
//go:embed index.html styles.css app.js
var Files embed.FS

// PublicTemplate 是公开页 SSR 模板（含 SEO meta + JSON island）。
//
//go:embed public.html
var PublicTemplate string

// ProjectTemplate 是项目详情页 SSR 模板。
//
//go:embed project.html
var ProjectTemplate string
