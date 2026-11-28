// Package policies embeds the framework's mandatory baseline and governance
// presets. The trusted evaluator always uses these embedded copies; they
// cannot be replaced by files in a pull request.
package policies

import "embed"

// FS contains baseline.yaml and presets/*.yaml.
//
//go:embed baseline.yaml presets/*.yaml
var FS embed.FS
