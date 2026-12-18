package main

import (
	_ "embed"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/danhorst/wrk"
	"github.com/danhorst/wrk/internal/beads"
	"github.com/danhorst/wrk/internal/harness"
	"github.com/danhorst/wrk/internal/interactive"
	"github.com/danhorst/wrk/internal/skill"
	"github.com/danhorst/wrk/internal/workspace"
)

// Release builds set these with -ldflags. Only Homebrew sets skillRoot.
var version, skillRoot string

//go:embed help.txt
var help string

func buildVersion(release string, info *debug.BuildInfo) string {
	if release != "" {
		return release
	}
	base := strings.TrimSpace(assets.Version)
	if info == nil {
		return base
	}
	var revision, dirty string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value[:min(7, len(setting.Value))]
		case "vcs.modified":
			if setting.Value == "true" {
				dirty = ".dirty"
			}
		}
	}
	if revision == "" {
		return base
	}
	return base + "+dev." + revision + dirty
}

func main() {
	info, _ := debug.ReadBuildInfo()
	os.Exit(run(os.Args[1:], buildVersion(version, info)))
}

func run(args []string, v string) int {
	if len(args) > 0 {
		switch args[0] {
		case "harness":
			return harness.Run(args[1:], skillRoot, assets.Skill)
		case "workspace":
			return workspace.Run(args)
		case "beads":
			return beads.Run(args[1:])
		case "skill":
			return skill.Run(args[1:], skillRoot, assets.Skill)
		}
		// A misspelled machine command must never fall through to fzf.
		for _, a := range args {
			switch a {
			case "--ensure", "--context", "--register", "--capabilities", "--json":
				return workspace.Run(args)
			}
		}
		switch args[0] {
		case "--version":
			fmt.Println("wrk", v)
			return 0
		case "--help":
			fmt.Print(help)
			return 0
		}
	}
	return interactive.Run(args)
}
