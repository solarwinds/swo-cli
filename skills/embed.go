// Package skills embeds the agent skills shipped with swo and installs them for coding agents.
package skills

import "embed"

// FS holds every skill as <name>/SKILL.md.
//
//go:embed swo/SKILL.md
var FS embed.FS
