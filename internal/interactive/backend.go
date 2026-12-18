package interactive

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type aoeSession struct {
	ID       string
	Path     string
	Title    string
	Tool     string
	Worktree struct {
		Branch string
		Main   string `json:"main_repo_path"`
	}
	trashed bool
}

type tmuxSession struct {
	name, path string
	attached   bool
}

func tmuxSessions(withPath bool) []tmuxSession {
	format := "#{session_name}\t#{session_attached}"
	if withPath {
		format += "\t#{session_path}"
	}
	var sessions []tmuxSession
	for _, line := range lines(output("tmux", "list-sessions", "-F", format)) {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) < 2 {
			continue
		}
		count, _ := strconv.Atoi(fields[1])
		s := tmuxSession{name: fields[0], attached: count > 0}
		if len(fields) == 3 {
			s.path = fields[2]
		}
		sessions = append(sessions, s)
	}
	return sessions
}

func agentTmux(sessions []tmuxSession, id string) tmuxSession {
	tail := "_" + id[:min(len(id), 8)]
	for _, s := range sessions {
		if strings.HasPrefix(s.name, "aoe_") && !strings.HasPrefix(s.name, "aoe_term_") && !strings.HasPrefix(s.name, "aoe_cterm_") && !strings.HasPrefix(s.name, "aoe_tool_") && strings.HasSuffix(s.name, tail) {
			return s
		}
	}
	return tmuxSession{}
}

func statusGlyph(status string, attached bool) string {
	switch status {
	case "error":
		return "✖"
	case "waiting":
		return "●"
	}
	if attached {
		return "◆"
	}
	if status == "running" {
		return "◐"
	}
	return "◇"
}

func (a *app) prime() {
	a.rows = nil
	if !a.aoe {
		for _, s := range tmuxSessions(true) {
			if !strings.HasPrefix(s.name, "wrk-") {
				continue
			}
			key, branch, split := strings.Cut(s.name, "__")
			a.rows = append(a.rows, row{s.name, key, branch, s.name, statusGlyph("", s.attached), s.path, !split})
		}
		return
	}
	a.loadAOE()
	sessions := tmuxSessions(false)
	for _, s := range a.all {
		if s.trashed {
			continue
		}
		project := s.Worktree.Main
		if project == "" {
			project = s.Path
		}
		status, _ := os.ReadFile(filepath.Join("/tmp", "aoe-hooks-"+strconv.Itoa(os.Getuid()), s.ID, "status"))
		line, _, _ := strings.Cut(string(status), "\n")
		glyph := statusGlyph(strings.TrimSpace(line), agentTmux(sessions, s.ID).attached)
		a.rows = append(a.rows, row{s.ID, project, s.Worktree.Branch, s.Title, glyph, s.Path, s.Title == filepath.Base(project)})
	}
}

func (a *app) loadAOE() {
	trashed := make(map[string]bool)
	for _, line := range lines(output("aoe", "session", "list-trash")) {
		if fields := strings.Fields(line); strings.HasPrefix(line, "  ") && len(fields) > 0 {
			trashed[fields[0]] = true
		}
	}
	a.all = nil
	var sessions []aoeSession
	if json.Unmarshal([]byte(output("aoe", "list", "--json")), &sessions) != nil {
		return
	}
	for _, s := range sessions {
		if s.ID == "" {
			continue
		}
		s.Path = strings.TrimSuffix(s.Path, "/")
		s.Worktree.Main = strings.TrimSuffix(s.Worktree.Main, "/")
		s.trashed = trashed[s.ID]
		a.all = append(a.all, s)
	}
}

func (a *app) attach(id string) error {
	if !a.aoe {
		if a.linked() {
			_ = quiet("tmux", "set-environment", "-t", "="+id, "SSH_AUTH_SOCK", a.socket)
		}
		if os.Getenv("TMUX") != "" {
			return foreground(exec.Command("tmux", "switch-client", "-t", "="+id))
		}
		return foreground(exec.Command("tmux", "attach", "-d", "-t", "="+id))
	}
	_ = a.command("aoe", "session", "start", id).Run()
	name := agentTmux(tmuxSessions(false), id).name
	if name == "" {
		fmt.Fprintf(os.Stderr, "wrk: no tmux session for aoe id '%s' — skipping option setup\n", id)
	} else {
		_ = quiet("tmux", "set-option", "-w", "-t", name+":", "allow-passthrough", "on")
		option := "failed"
		for _, s := range a.all {
			if !s.trashed && s.ID == id && s.Tool == a.shellTool {
				option = "off"
				break
			}
		}
		_ = quiet("tmux", "set-option", "-p", "-t", name+":", "remain-on-exit", option)
	}
	return foreground(a.command("aoe", "session", "attach", id))
}

func (a *app) kill(id string) {
	if a.aoe {
		_ = quiet("aoe", "remove", id)
		return
	}
	_ = quiet("tmux", "kill-session", "-t", "="+id)
}
func (a *app) purge(path, rel, branch string) {
	if !a.aoe {
		a.kill(tmuxKey("git", rel) + "__" + sessionLabel(branch))
		return
	}
	for _, s := range a.all {
		if s.Path == path {
			_ = quiet("aoe", "remove", s.ID, "--purge")
		}
	}
}

func (a *app) findAOE(path, title string, trashed bool) string {
	for _, s := range a.all {
		if s.Path == path && s.Title == title && s.trashed == trashed {
			return s.ID
		}
	}
	return ""
}

func (a *app) open(kind, path, rel, dir, label, branch string) error {
	suffix := branch
	if suffix == "" {
		suffix = label
	}
	if !a.aoe {
		name := tmuxKey(kind, path)
		if suffix != "" {
			name += "__" + sessionLabel(suffix)
		}
		if quiet("tmux", "has-session", "-t", "="+name) != nil {
			if err := foreground(a.command("tmux", "new-session", "-ds", name, "-c", dir)); err != nil {
				return err
			}
			_ = foreground(exec.Command("tmux", "set-option", "-w", "-t", "="+name+":", "allow-passthrough", "on"))
		}
		return a.attach(name)
	}
	title := filepath.Base(path)
	if suffix != "" {
		title += "-" + branchName(suffix)
	}
	group := filepath.Dir(rel)
	if kind == "vault" {
		group = "vaults"
	}
	if id := a.findAOE(dir, title, false); id != "" {
		return a.attach(id)
	}
	if id := a.findAOE(dir, title, true); id != "" {
		cmd := a.command("aoe", "session", "restore", id)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		a.loadAOE()
		return a.attach(id)
	}
	args := []string{"add", dir}
	tool := a.shellTool
	if branch != "" {
		args = []string{"add", path, "-w", branch}
		tool = "claude"
	}
	args = append(args, "-t", title, "-g", group, "--tool", tool, "--trust-hooks")
	cmd := a.command("aoe", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	a.loadAOE()
	id := a.findAOE(dir, title, false)
	if id == "" {
		err := fmt.Errorf("wrk: aoe created no session for '%s'", title)
		fmt.Fprintln(os.Stderr, err)
		if message := strings.TrimRight(string(out), "\n"); message != "" {
			fmt.Fprintln(os.Stderr, message)
		}
		return err
	}
	return a.attach(id)
}
