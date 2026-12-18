package interactive

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

const legend = "✖ error  ● waiting  ◆ attached  ◐ running  ◇ idle"

type row struct {
	key, project, branch, label, glyph, path string
	defaultSession                           bool
}

type app struct {
	projects, worktrees, socket, shellTool string
	aoe                                    bool
	rows                                   []row
	all                                    []aoeSession
	input                                  *bufio.Reader
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func canonDir(path string) string {
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		if absolute, err := filepath.Abs(path); err == nil {
			if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
				return resolved
			}
		}
	}
	return strings.TrimSuffix(path, "/")
}

func sanitize(s, special string, replacement byte) string {
	var out strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(special, rune(c)) {
			out.WriteByte(c)
		} else {
			out.WriteByte(replacement)
		}
	}
	return out.String()
}

func branchName(s string) string   { return sanitize(s, "._-", '-') }
func sessionLabel(s string) string { return sanitize(s, "", '_') }

func pathExists(path string) bool { _, err := os.Stat(path); return err == nil }
func isDir(path string) bool      { info, err := os.Stat(path); return err == nil && info.IsDir() }
func available(name string) bool  { _, err := exec.LookPath(name); return err == nil }

func output(name string, args ...string) string {
	data, _ := exec.Command(name, args...).Output()
	return strings.TrimRight(string(data), "\n")
}
func quiet(name string, args ...string) error { return exec.Command(name, args...).Run() }
func foreground(cmd *exec.Cmd) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
func glyphRank(glyph string) int {
	for i, g := range []string{"◇", "◐", "◆", "●", "✖"} {
		if glyph == g {
			return i + 1
		}
	}
	return 0
}
func (a *app) indicator(project string, branches ...string) string {
	best := " "
	for _, r := range a.rows {
		if r.project != project || glyphRank(r.glyph) <= glyphRank(best) {
			continue
		}
		matches := len(branches) == 0
		for _, branch := range branches {
			matches = matches || r.branch == branch
		}
		if matches {
			best = r.glyph
		}
	}
	return best
}
func (a *app) sessions(project string) []row {
	var matches []row
	for _, r := range a.rows {
		if r.key != "" && (project == "" || r.project == project) {
			matches = append(matches, r)
		}
	}
	return matches
}
func tmuxKey(kind, path string) string {
	prefix := "wrk-"
	if kind == "vault" {
		prefix = "wrk-vault-"
	}
	return prefix + sessionLabel(filepath.Base(path))
}
func (a *app) projectKey(kind, path string) string {
	if a.aoe {
		return path
	}
	return tmuxKey(kind, path)
}
func (a *app) worktreeInd(project, branch string) string {
	return a.indicator(a.projectKey("git", filepath.Join(a.projects, project)), branch, sessionLabel(branch))
}

func (a *app) read(prompt string, writer io.Writer) string {
	fmt.Fprint(writer, prompt)
	value, _ := a.input.ReadString('\n')
	return strings.Trim(value, " \t\n")
}

func fzf(rows []string, field, preview string, extraEnv []string, options ...string) (string, error) {
	args := append([]string{"--delimiter=\t", "--with-nth=" + field, "--preview", preview}, options...)
	cmd := exec.Command("fzf", args...)
	cmd.Stdin = strings.NewReader(strings.Join(rows, "\n") + "\n")
	cmd.Stderr = os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	data, err := cmd.Output()
	return strings.TrimRight(string(data), "\n"), err
}

func selection(s string) (string, []string) {
	selected := strings.Split(s, "\n")
	return selected[0], strings.Split(selected[len(selected)-1], "\t")
}

func (a *app) killConfirm(key, label string) {
	switch a.read(fmt.Sprintf("Terminate '%s'? [y/N] ", label), os.Stderr) {
	case "y", "Y":
		a.kill(key)
		a.prime()
	}
}

func (a *app) sessionPicker(kill bool, project, query string) (bool, error) {
	prompt, header := "Session: ", "enter: attach  <C-d>: terminate  "+legend
	if kill {
		prompt, header = "Terminate: ", "enter: terminate  "+legend
	}
	for {
		var rows []string
		for _, r := range a.sessions(project) {
			rows = append(rows, r.key+"\t"+r.glyph+" "+r.label+"\t"+r.path)
		}
		if len(rows) == 0 {
			return true, nil
		}
		result, _ := fzf(rows, "2", "tree -C -L 1 {3}", nil, "--prompt="+prompt, "--query", query, "--expect=ctrl-d", "--header="+header)
		key, fields := selection(result)
		if len(fields) < 2 {
			return false, nil
		}
		if kill || key == "ctrl-d" {
			a.killConfirm(fields[0], fields[1])
			continue
		}
		return false, a.attach(fields[0])
	}
}

func Run(args []string) int {
	home := os.Getenv("HOME")
	a := &app{
		projects:  canonDir(env("WRK_PROJECT_ROOT", filepath.Join(home, "git"))),
		worktrees: canonDir(env("WRK_WORKTREE_ROOT", filepath.Join(home, ".wrk", "worktrees"))),
		shellTool: env("WRK_AOE_SHELL_TOOL", "shell"),
		input:     bufio.NewReader(os.Stdin),
	}
	a.socket = filepath.Join(filepath.Dir(a.worktrees), "ssh-auth-sock")
	a.selectBackend(home)
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	var err error
	switch arg(0) {
	case "--list":
		a.list()
	case "--clean":
		a.clean()
	case "--kill":
		a.prime()
		if empty, _ := a.sessionPicker(true, "", arg(1)); empty {
			fmt.Fprintln(os.Stderr, "wrk: no active sessions")
		}
	default:
		a.syncAgent()
		err = a.projectPicker(arg(0), arg(1))
	}
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() > 0 {
		return exit.ExitCode()
	}
	if err != nil {
		return 1
	}
	return 0
}

func (a *app) syncAgent() {
	if info, err := os.Stat(os.Getenv("SSH_AUTH_SOCK")); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err := os.MkdirAll(filepath.Dir(a.socket), 0755); err != nil {
			return
		}
		// Renaming a fresh symlink avoids a gap during concurrent reattachments.
		tmp, err := os.MkdirTemp(filepath.Dir(a.socket), ".ssh-auth-")
		if err != nil {
			return
		}
		defer os.RemoveAll(tmp)
		link := filepath.Join(tmp, "socket")
		if os.Symlink(os.Getenv("SSH_AUTH_SOCK"), link) == nil {
			_ = os.Rename(link, a.socket)
		}
	}
}

func (a *app) linked() bool {
	info, err := os.Lstat(a.socket)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func (a *app) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	if a.linked() {
		cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+a.socket)
	}
	return cmd
}

func (a *app) selectBackend(home string) {
	switch want := env("WRK_BACKEND", "tmux"); want {
	case "tmux":
		return
	case "aoe", "auto":
		if !available("aoe") {
			if want == "aoe" {
				fmt.Fprintln(os.Stderr, "wrk: WRK_BACKEND=aoe but aoe is not on PATH — using plain tmux sessions")
			}
			return
		}
	default:
		fmt.Fprintf(os.Stderr, "wrk: unknown WRK_BACKEND '%s' (expected tmux, aoe, or auto) — using tmux\n", want)
		return
	}
	a.aoe = true
	cfg := filepath.Join(env("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "agent-of-empires", "config.toml")
	if !pathExists(cfg) {
		legacy := filepath.Join(home, ".agent-of-empires", "config.toml")
		if pathExists(legacy) {
			cfg = legacy
		}
	}
	data, _ := os.ReadFile(cfg)
	for _, line := range lines(string(data)) {
		if strings.HasPrefix(line, "[") {
			break
		}
		name, value, _ := strings.Cut(line, "=")
		if strings.TrimRightFunc(name, unicode.IsSpace) == "environment" && strings.Contains(value, "SSH_AUTH_SOCK") {
			return
		}
	}
	fmt.Fprintf(os.Stderr, "wrk: aoe SSH agent forwarding not configured — add this line to %s:\n  environment = [\"SSH_AUTH_SOCK\"]\n", cfg)
}
