package interactive

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/danhorst/wrk/internal/workspace"
)

type projectEntry struct {
	kind, path, rel string
	tree            workspace.Worktree
}

// Keep each display value on a single line. Escape backslashes too so a
// literal backslash-n stays distinguishable from a newline.
func display(s string) string {
	quoted := strconv.Quote(s)
	return strings.ReplaceAll(quoted[1:len(quoted)-1], `\"`, `"`)
}

func (p projectEntry) branch() string {
	switch {
	case p.tree.Failed:
		return "(discovery failed)"
	case p.tree.Branch == "":
		return "(detached)"
	default:
		return p.tree.Branch
	}
}

func (p projectEntry) description() string {
	if p.kind == "vault" {
		return "📓 " + display(filepath.Base(p.path))
	}
	name := display(p.rel)
	if p.kind == "worktree" && !p.tree.Failed {
		name += "  [worktree]"
	}
	return name + "  " + display(p.branch()) + "  " + display(p.path) + p.warning()
}

func (p projectEntry) warning() string {
	if p.tree.Unavailable {
		return " [unavailable]"
	}
	return ""
}

func (a *app) glyph(p projectEntry) string {
	if p.kind != "worktree" {
		return a.indicator(a.projectKey(p.kind, p.path))
	}
	best := " "
	for _, r := range a.rows {
		if r.path == p.path && glyphRank(r.glyph) > glyphRank(best) {
			best = r.glyph
		}
	}
	return best
}

func (a *app) projectsAndTrees() []projectEntry {
	var roots, linked []string
	for _, path := range globChildren(a.projects, 2) {
		marker := filepath.Join(path, ".git")
		if isDir(marker) {
			roots = append(roots, path)
		} else if pathExists(marker) {
			linked = append(linked, path)
		}
	}
	var entries []projectEntry
	for _, tree := range workspace.DiscoverWorktrees(append(roots, linked...)) {
		rel, _ := filepath.Rel(a.projects, tree.Project)
		kind := "worktree"
		if tree.Main && tree.Path == canonDir(tree.Project) {
			kind = "git"
		}
		entries = append(entries, projectEntry{kind, tree.Path, rel, tree})
	}
	return entries
}

func (a *app) list() {
	a.prime()
	fmt.Printf("%-42s %-30s %-8s %-6s %s\n", "WORKTREE", "BRANCH", "PORT", "STATUS", "PATH")
	seen := make(map[string]bool)
	printTree := func(name, branch, path, glyph, warning string, available bool) {
		seen[path] = true
		port := "—"
		if available {
			env := filepath.Join(path, ".env")
			if info, err := os.Lstat(env); err == nil && info.Mode().IsRegular() {
				if values := portValues(env); len(values) > 0 {
					port = strings.Join(values, ",")
				}
			}
		}
		fmt.Printf("%-42s %-30s %-8s %-6s %s%s\n", display(name), display(branch), display(port), glyph, display(path), warning)
	}
	for _, p := range a.projectsAndTrees() {
		printTree(p.rel, p.branch(), p.path, a.glyph(p), p.warning(), !p.tree.Unavailable && !p.tree.Failed)
	}
	// Preserve legacy three-level entries whose source isn't a known project.
	for _, wt := range globChildren(a.worktrees, 3) {
		if !pathExists(filepath.Join(wt, ".git")) {
			continue
		}
		path := canonDir(wt)
		if seen[path] {
			continue
		}
		rel, _ := filepath.Rel(a.worktrees, wt)
		branch := gitOutput(path, "branch", "--show-current")
		if branch == "" {
			branch = "(detached)"
		}
		printTree(rel, branch, path, a.worktreeInd(filepath.Dir(rel), filepath.Base(rel)), "", true)
	}
	if len(seen) > 0 {
		fmt.Printf("\n%s\n", legend)
	} else {
		fmt.Println("No worktrees found.")
	}
}
