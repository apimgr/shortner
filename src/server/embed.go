// See AI.md PART 7 "Embedded Assets" and PART 16 "Embedding Templates".
package server

import "embed"

// TemplateFS embeds the complete server-rendered page set.
//
//go:embed template
var TemplateFS embed.FS

// StaticFS embeds the server's static assets.
//
//go:embed static
var StaticFS embed.FS
