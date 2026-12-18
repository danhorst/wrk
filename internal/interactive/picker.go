package interactive

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type projectEntry struct{ kind, path, rel, display string }

func (a *app) discoverProjects() []projectEntry {
	var projects []projectEntry
	for _, p := range globChildren(a.projects, 2) {
		if !isDir(filepath.Join(p, ".git")) {
			continue
		}
		rel, _ := filepath.Rel(a.projects, p)
		projects = append(projects, projectEntry{"git", p, rel, rel})
	}
	marker := env("WRK_VAULT_MARKER", ".wrk-vault")
	for _, root := range filepath.SplitList(os.Getenv("WRK_VAULT_ROOTS")) {
		if !isDir(root) {
			continue
		}
		vaults := []string{root}
		if !pathExists(filepath.Join(root, marker)) {
			vaults = globChildren(root, 1)
		}
		for _, vault := range vaults {
			if !isDir(vault) || !pathExists(filepath.Join(vault, marker)) {
				continue
			}
			path := canonDir(vault)
			projects = append(projects, projectEntry{"vault", path, "", "📓 " + filepath.Base(path)})
		}
	}
	return projects
}

func (a *app) projectPicker(query, requestedBranch string) error {
	for {
		projects := a.discoverProjects()
		if len(projects) == 0 {
			return nil
		}
		a.prime()
		var rows []string
		for _, p := range projects {
			glyph := a.indicator(a.projectKey(p.kind, p.path))
			rows = append(rows, p.kind+"\t"+p.path+"\t"+p.rel+"\t"+glyph+" "+p.display)
		}
		result, err := fzf(rows, "4", "tree -C -L 1 {2}", nil,
			"--prompt=What do you want to work on? ", "--query", query, "--expect=ctrl-o,ctrl-t,ctrl-x,ctrl-d",
			"--header=<C-o>: + worktree  <C-t>: + session  <C-x>: filter active  <C-d>: terminate  📓 vault\n"+legend)
		if err != nil || result == "" {
			return err
		}
		key, fields := selection(result)
		if key == "ctrl-x" {
			empty, attachErr := a.sessionPicker(false, "", "")
			if empty {
				_ = foreground(exec.Command("tmux", "display-message", "No active sessions"))
				continue
			}
			return attachErr
		}
		if len(fields) < 3 || fields[1] == "" {
			return nil
		}
		kind, path, rel := fields[0], fields[1], fields[2]
		project := a.projectKey(kind, path)
		if key == "ctrl-d" {
			sessions := a.sessions(project)
			switch len(sessions) {
			case 0:
				name := rel
				if name == "" {
					name = filepath.Base(path)
				}
				_ = foreground(exec.Command("tmux", "display-message", "No sessions for "+name))
			case 1:
				a.killConfirm(sessions[0].key, sessions[0].label)
			default:
				_, _ = a.sessionPicker(true, project, "")
			}
			continue
		}
		return a.openSelection(kind, path, rel, project, key, requestedBranch)
	}
}

func (a *app) openSelection(kind, path, rel, project, key, requestedBranch string) error {
	var label, rawBranch string
	switch {
	case requestedBranch != "" && kind == "vault":
		label = requestedBranch
	case requestedBranch != "":
		rawBranch = requestedBranch
	case key == "ctrl-o" && kind != "vault":
		rawBranch = a.pickBranch(path, project)
		if rawBranch == "" {
			return nil
		}
	case key == "ctrl-t":
		label = a.read("Session name: ", os.Stderr)
		if label == "" {
			return nil
		}
	default:
		for {
			sessions := a.sessions(project)
			if len(sessions) == 0 || len(sessions) == 1 && sessions[0].defaultSession {
				break
			}
			var rows []string
			for _, r := range sessions {
				label := r.label
				if r.defaultSession {
					label = "[default]"
				}
				rows = append(rows, r.key+"\t"+r.glyph+" "+label)
			}
			rows = append(rows, "[new session]\t  [new session]")
			if kind != "vault" {
				rows = append(rows, "[new worktree]\t  [new worktree]")
			}
			result, _ := fzf(rows, "2", "", nil, "--prompt=Session? ", "--expect=ctrl-d", "--header=<C-d>: terminate  "+legend)
			key, fields := selection(result)
			if len(fields) < 2 {
				return nil
			}
			id := fields[0]
			if key == "ctrl-d" {
				if id != "[new session]" && id != "[new worktree]" {
					a.killConfirm(id, fields[1])
				}
				continue
			}
			switch id {
			case "[new session]", "[new worktree]":
				name := a.read("Session name: ", os.Stdout)
				if name == "" {
					return nil
				}
				if id == "[new session]" {
					label = name
				} else {
					rawBranch = name
				}
			default:
				return a.attach(id)
			}
			break
		}
	}
	dir := path
	if rawBranch != "" {
		resolved, err := a.resolveWorktree(path, rel, rawBranch)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return err
		}
		dir = resolved
	}
	if kind != "vault" && dir == path && available("mise") {
		if err := quiet("mise", "trust", dir); err != nil {
			return err
		}
	}
	return a.open(kind, path, rel, dir, label, branchName(rawBranch))
}
