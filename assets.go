// Package assets embeds the files distributed with the wrk executable.
package assets

import _ "embed"

//go:embed VERSION
var Version string

//go:embed skills/wrk-workspaces/SKILL.md
var Skill []byte
