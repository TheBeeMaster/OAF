// Package skills embeds the built-in OAF Agent Skills so that the reference
// CLI can list, install and verify them offline.
package skills

import "embed"

// FS contains every built-in skill directory, for example
// "core/discover-work/SKILL.md".
//
//go:embed */*/SKILL.md
var FS embed.FS
