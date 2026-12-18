package interactive

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/danhorst/wrk/internal/workspace"
)

func gitOutput(path string, args ...string) string {
	return output("git", append([]string{"-C", path}, args...)...)
}
func gitQuiet(path string, args ...string) error {
	return quiet("git", append([]string{"-C", path}, args...)...)
}

func (a *app) resolveWorktree(path, rel, branch string) (string, error) {
	name := branchName(branch)
	if name == "." || name == ".." || name == "" {
		return "", fmt.Errorf("invalid worktree directory for branch %q", branch)
	}
	target := filepath.Join(a.worktrees, rel, name)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return "", err
	}
	if !isDir(target) {
		var args []string
		if gitQuiet(path, "show-ref", "--verify", "--quiet", "refs/heads/"+branch) == nil {
			args = []string{target, branch}
		} else {
			_ = gitQuiet(path, "fetch", "--quiet", "origin")
			if gitQuiet(path, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch) == nil {
				args = []string{"--track", "-b", branch, target, "origin/" + branch}
			} else {
				args = []string{"-b", branch, target}
			}
		}
		cmd := exec.Command("git", append([]string{"-C", path, "worktree", "add"}, args...)...)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			return "", err
		}
	}
	return target, a.setupEnv(path, target)
}

func globChildren(path string, depth int) []string {
	paths := []string{path}
	for range depth {
		var next []string
		for _, parent := range paths {
			entries, _ := os.ReadDir(parent)
			for _, entry := range entries {
				if !strings.HasPrefix(entry.Name(), ".") {
					next = append(next, filepath.Join(parent, entry.Name()))
				}
			}
		}
		paths = next
	}
	return paths
}

func portValues(path string) []string {
	data, _ := os.ReadFile(path)
	var values []string
	for _, line := range lines(string(data)) {
		if value, ok := strings.CutPrefix(line, "WRK_PORT="); ok {
			raw, _, _ := strings.Cut(value, "=")
			values = append(values, raw)
		}
	}
	return values
}

func (a *app) setupEnv(path, target string) error {
	envPath := filepath.Join(target, ".env")
	if !pathExists(envPath) {
		if data, err := os.ReadFile(filepath.Join(path, ".env")); err == nil {
			var content strings.Builder
			for _, line := range lines(strings.TrimSuffix(string(data), "\n")) {
				if !strings.HasPrefix(line, "WRK_PORT=") {
					content.WriteString(line)
					content.WriteByte('\n')
				}
			}
			if err := os.WriteFile(envPath, []byte(content.String()), 0666); err != nil {
				return err
			}
		}
	}
	if len(portValues(envPath)) == 0 {
		used := make(map[string]bool)
		for _, wt := range globChildren(a.worktrees, 3) {
			for _, val := range portValues(filepath.Join(wt, ".env")) {
				used[val] = true
			}
		}
		written := false
		for _, offset := range rand.Perm(6001) {
			port := strconv.Itoa(3000 + offset)
			if used[port] {
				continue
			}
			if quiet("lsof", "-iTCP:"+port, "-sTCP:LISTEN", "-t") == nil {
				continue
			}
			file, err := os.OpenFile(envPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0666)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(file, "WRK_PORT=%s\n", port)
			closeErr := file.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			written = true
			break
		}
		if !written {
			return fmt.Errorf("no available WRK_PORT")
		}
	}
	if available("mise") {
		return quiet("mise", "trust", target)
	}
	fmt.Fprintln(os.Stderr, "wrk: mise not found — WRK_PORT set in .env but won't auto-load")
	return nil
}

func (a *app) pickBranch(path, project string) string {
	_ = gitQuiet(path, "fetch", "--quiet", "--prune", "origin")
	a.prime()
	branches := append([]string{"[new]"}, lines(gitOutput(path, "branch", "--format=%(refname:short)"))...)
	for _, name := range lines(gitOutput(path, "branch", "-r", "--format=%(refname:short)")) {
		name = strings.TrimPrefix(name, "origin/")
		if !strings.HasPrefix(name, "HEAD") {
			branches = append(branches, name)
		}
	}
	slices.Sort(branches)
	var rows []string
	for _, branch := range slices.Compact(branches) {
		if branch == "" {
			continue
		}
		glyph := " "
		if branch != "[new]" {
			for _, r := range a.sessions(project) {
				if r.branch == branchName(branch) || r.branch == sessionLabel(branch) {
					glyph = r.glyph
					break
				}
			}
		}
		rows = append(rows, branch+"\t"+glyph+" "+branch)
	}
	selected, err := fzf(rows, "2", "", nil, "--prompt=Branch: ", "--header=[new] for new branch  "+legend)
	if err != nil {
		return ""
	}
	branch, _, _ := strings.Cut(selected, "\t")
	if branch == "[new]" {
		return a.read("Branch name: ", os.Stderr)
	}
	return branch
}

func (a *app) list() {
	a.prime()
	fmt.Printf("%-42s %-30s %-8s %s\n", "WORKTREE", "BRANCH", "PORT", "STATUS")
	found := false
	for _, wt := range globChildren(a.worktrees, 3) {
		if !pathExists(filepath.Join(wt, ".git")) {
			continue
		}
		found = true
		rel, _ := filepath.Rel(a.worktrees, wt)
		data, err := exec.Command("git", "-C", wt, "branch", "--show-current").Output()
		branch := strings.TrimRight(string(data), "\n")
		if err != nil {
			branch = "(detached)"
		}
		values := portValues(filepath.Join(wt, ".env"))
		if len(values) == 0 {
			values = []string{"—"}
		}
		fmt.Printf("%-42s %-30s %-8s %s\n", rel, branch, strings.Join(values, "\n"), a.worktreeInd(filepath.Dir(rel), filepath.Base(rel)))
	}
	if found {
		fmt.Printf("\n%s\n", legend)
	} else {
		fmt.Println("No worktrees found.")
	}
}

var assignment = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

func realDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func (a *app) clean() {
	type checkout struct{ source, target, branch, token string }
	candidates := make(map[string]checkout)
	var merged, unmerged []string
	for _, org := range globChildren(a.worktrees, 1) {
		if !realDir(org) || assignment.MatchString(filepath.Base(org)) {
			continue
		}
		for _, project := range globChildren(org, 1) {
			if !realDir(project) {
				continue
			}
			projectRel, _ := filepath.Rel(a.worktrees, project)
			source := filepath.Join(a.projects, projectRel)
			if !isDir(filepath.Join(source, ".git")) {
				continue
			}
			for _, wt := range globChildren(project, 1) {
				rel, _ := filepath.Rel(a.worktrees, wt)
				if strings.ContainsAny(rel, "\t\n") || !pathExists(filepath.Join(wt, ".git")) {
					continue
				}
				branch, token, err := workspace.CheckCleanup(source, wt)
				if err != nil {
					continue
				}
				candidates[rel] = checkout{source, wt, branch, token}
				base := gitOutput(source, "symbolic-ref", "--short", "HEAD")
				if base == "" {
					base = "main"
				}
				_ = gitQuiet(source, "fetch", "--quiet", "--no-auto-maintenance", "origin", base)
				if slices.Contains(lines(gitOutput(source, "branch", "--merged", "origin/"+base, "--format=%(refname:short)")), branch) {
					merged = append(merged, rel)
				} else {
					unmerged = append(unmerged, rel)
				}
			}
		}
	}
	if len(candidates) == 0 {
		fmt.Println("No worktrees found.")
		return
	}
	a.prime()
	pick := func(rels []string, options ...string) []string {
		if len(rels) == 0 {
			return nil
		}
		var rows []string
		for _, rel := range rels {
			rows = append(rows, rel+"\t"+a.worktreeInd(filepath.Dir(rel), filepath.Base(rel))+" "+rel)
		}
		result, _ := fzf(rows, "2", `tree -C -L 1 "$WORKTREE_ROOT"/{1}`, []string{"WORKTREE_ROOT=" + a.worktrees}, append([]string{"--multi"}, options...)...)
		return lines(result)
	}
	selected := pick(merged, "--bind", "load:select-all", "--prompt=Remove merged worktrees? ", "--header=TAB to deselect, ENTER to confirm  "+legend)
	selected = append(selected, pick(unmerged, "--prompt=Also remove unmerged worktrees? ", "--header=TAB to select, ENTER to skip  "+legend)...)
	for _, line := range selected {
		rel, _, _ := strings.Cut(line, "\t")
		c, ok := candidates[rel]
		if !ok {
			continue
		}
		if err := workspace.RemoveCleanup(c.source, c.target, c.branch, c.token); err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		a.purge(c.target, filepath.Dir(rel), filepath.Base(rel))
		fmt.Println("Removed:", rel)
	}
}
