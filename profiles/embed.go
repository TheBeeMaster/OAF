// Package profiles embeds the built-in OAF profiles.
package profiles

import "embed"

// FS contains every built-in profile.yaml, keyed by profile ID path
// (for example "languages/go/profile.yaml").
//
//go:embed base/profile.yaml */*/profile.yaml
var FS embed.FS
