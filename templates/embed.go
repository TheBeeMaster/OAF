// Package templates embeds the adoption scaffolding written by `af init`.
package templates

import "embed"

// FS contains the templates.
//
//go:embed AGENTS.md.tmpl labels.yaml ruleset.json event-policy.json agent-framework github
var FS embed.FS
