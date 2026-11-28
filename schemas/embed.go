// Package schemas embeds the versioned OAF JSON Schema contracts so the
// reference implementation always validates against the schemas it was
// released with.
package schemas

import "embed"

// FS contains the schema documents, rooted at this directory
// (for example "v1alpha1/project.schema.json").
//
//go:embed v1alpha1/*.schema.json
var FS embed.FS
