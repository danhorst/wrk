// Package beads routes bd commands to explicitly selected graph stores.
package beads

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

const usage = `Usage: wrk beads GRAPH --actor ACTOR BD_COMMAND [ARGS...]
       wrk beads GRAPH --actor ACTOR --resolve-store
       wrk beads --help | --version
Example: wrk beads synthetic --actor session-a ready --json
Stores: ${BEADS_WORKSPACES:-~/.local/share/beads/workspaces}/GRAPH
`

var graphName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var help = []string{"help", "-h", "--help"}
var version = []string{"version", "-V", "--version"}

func Run(args []string) int {
	status, err := run(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wrk beads:", err)
		return 1
	}
	return status
}

func run(args []string) (int, error) {
	if len(args) == 0 {
		fmt.Print(usage)
		return 64, nil
	}
	if len(args) == 1 && slices.Contains(help, args[0]) {
		fmt.Print(usage)
		return 0, nil
	}
	env := childEnv()
	if len(args) == 1 && slices.Contains(version, args[0]) {
		return forward(env, []string{"--version"})
	}
	name, args := args[0], args[1:]
	if !graphName.MatchString(name) {
		return 0, errors.New("graph names must start with a lowercase letter; use a-z, 0-9, -")
	}
	if len(args) == 1 && (slices.Contains(help, args[0]) || slices.Contains(version, args[0])) {
		return forward(env, args)
	}
	if len(args) < 3 || args[0] != "--actor" || strings.HasPrefix(args[1], "-") ||
		(strings.HasPrefix(args[2], "-") && args[2] != "--resolve-store") {
		return 0, errors.New("supply --actor ACTOR after the graph, followed by a command")
	}

	actor, args := args[1], args[2:]
	if !utf8.ValidString(actor) {
		return 0, errors.New("--actor must be valid UTF-8")
	}
	if len(actor) < 1 || len(actor) > 255 || strings.ContainsFunc(actor, unicode.IsControl) {
		return 0, errors.New("--actor must contain 1–255 UTF-8 bytes and no control characters")
	}
	if err := validateOptions(args, actor); err != nil {
		return 0, err
	}
	if len(args) != 1 && slices.Contains(args, "--resolve-store") {
		return 0, errors.New("--resolve-store takes no extra arguments")
	}
	root, err := workspacesRoot()
	if err != nil {
		return 0, err
	}
	command := args[0]
	var workspace, store string
	if command != "init" {
		workspace, store, err = resolveStore(root, name)
		if err != nil {
			return 0, err
		}
		if command == "--resolve-store" {
			fmt.Println(store)
			return 0, nil
		}
	} else if len(args) != 1 {
		return 0, errors.New("init takes no extra arguments")
	}
	mask := syscall.Umask(0o077)
	defer syscall.Umask(mask)
	bd, env, err := beadsTools(env)
	if err != nil {
		return 0, err
	}
	if command == "init" {
		workspace = filepath.Join(root, name)
		store = filepath.Join(workspace, ".beads")
		if err := os.MkdirAll(root, 0o700); err != nil {
			return 0, err
		}
		if err := os.Mkdir(workspace, 0o700); err != nil {
			if errors.Is(err, os.ErrExist) {
				return 0, fmt.Errorf("%s exists; inspect it instead of reinitializing", workspace)
			}
			return 0, err
		}
		git := exec.Command("git", "init", "--quiet", workspace)
		git.Env, git.Stdin, git.Stdout, git.Stderr = env, os.Stdin, os.Stdout, os.Stderr
		if status, err := exitStatus(git.Run()); status != 0 || err != nil {
			return status, err
		}
		args = []string{"init", "--server", "--prefix", name, "--skip-hooks", "--skip-agents", "--non-interactive"}
	}
	env = append(env, "BEADS_DIR="+store, "BEADS_ACTOR="+actor)
	base := []string{bd, "--sandbox", "--dolt-auto-commit=on", "--actor=" + actor}
	if len(args) == 1 && command == "mermaid" {
		cmd := exec.Command(bd, append(base[1:], "export")...)
		cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stderr = workspace, env, os.Stdin, os.Stderr
		output, err := cmd.Output()
		if err != nil {
			return exitStatus(err)
		}
		return 0, mermaid(string(output))
	}
	if err := os.Chdir(workspace); err != nil {
		return 0, err
	}
	return 0, syscall.Exec(bd, append(base, args...), env)
}

func validateOptions(args []string, actor string) error {
	for i, arg := range args {
		flag, value, hasValue := strings.Cut(arg, "=")
		short := ""
		if len(arg) > 1 && arg[0] == '-' && arg[1] != '-' {
			short = strings.TrimLeft(arg[1:], "hVqv")
		}
		switch flag {
		case "--actor":
			return errors.New("supply --actor once, immediately after the graph")
		case "--global", "--repo", "--db", "--database", "--directory":
			return errors.New("select a graph by name; database/directory overrides are unsupported")
		}
		if strings.HasPrefix(strings.TrimLeft(short, "f"), "C") {
			return errors.New("select a graph by name; database/directory overrides are unsupported")
		}
		if (args[0] == "comment" || args[0] == "comments") && strings.HasPrefix(short, "a") {
			flag, value, hasValue = "--author", strings.TrimPrefix(short[1:], "="), len(short) > 1
		}
		if flag == "--author" {
			if !hasValue && i+1 < len(args) {
				value = args[i+1]
			}
			if value != actor {
				return errors.New("--author must match --actor")
			}
		}
	}
	return nil
}

func workspacesRoot() (string, error) {
	path, ok := os.LookupEnv("BEADS_WORKSPACES")
	if !ok {
		path = "~/.local/share/beads/workspaces"
	}
	if strings.HasPrefix(path, "~") {
		username, suffix, _ := strings.Cut(path[1:], "/")
		var home string
		var err error
		if username == "" {
			home, err = os.UserHomeDir()
		} else {
			var account *user.User
			account, err = user.Lookup(username)
			if err == nil {
				home = account.HomeDir
			}
		}
		if err != nil {
			return "", errors.New("cannot resolve BEADS_WORKSPACES")
		}
		path = filepath.Join(home, suffix)
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("BEADS_WORKSPACES must be absolute")
	}
	root, err := canonicalRoot(path)
	if err != nil {
		return "", errors.New("cannot resolve BEADS_WORKSPACES")
	}
	return root, nil
}

// Resolve any existing ancestors, including a configured symlinked root.
func canonicalRoot(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	dir := filepath.Dir(path)
	if dir == path {
		return "", err
	}
	ancestor, err := canonicalRoot(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(ancestor, filepath.Base(path)), nil
}

func within(path, directory string) bool {
	return path == directory || strings.HasPrefix(path, strings.TrimSuffix(directory, "/")+"/")
}

func resolveStore(root, name string) (workspace, store string, err error) {
	path := filepath.Join(root, name)
	missing := fmt.Errorf("graph missing or incomplete: %s; use 'wrk beads %s --actor ACTOR init' for a new store", path, name)
	workspace, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", missing
	}
	store, err = filepath.EvalSymlinks(filepath.Join(workspace, ".beads"))
	if err != nil {
		return "", "", missing
	}
	metadata, err := filepath.EvalSymlinks(filepath.Join(store, "metadata.json"))
	if err != nil {
		return "", "", missing
	}
	if !within(workspace, root) || !within(store, root) || !within(metadata, store) {
		return "", "", fmt.Errorf("graph escapes its configured store: %s", path)
	}
	for _, dir := range []string{workspace, store} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return "", "", fmt.Errorf("graph missing or incomplete: %s", path)
		}
	}
	info, err := os.Stat(metadata)
	if err != nil || !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("graph missing or incomplete: %s", path)
	}
	return workspace, store, nil
}

func childEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "BEADS_") || strings.HasPrefix(entry, "BD_") ||
			strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "DO_NOT_TRACK=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "DO_NOT_TRACK=1", "BD_DOLT_AUTO_COMMIT=on")
}

func beadsTools(env []string) (string, []string, error) {
	var paths []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			paths = append(paths, dir)
		}
	}
	env = slices.DeleteFunc(env, func(v string) bool { return strings.HasPrefix(v, "PATH=") })
	withPath := func(paths []string) []string {
		return append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)))
	}
	bd := findTool(paths, "bd")
	if bd != "" && findTool(paths, "dolt") != "" {
		return bd, withPath(paths), nil
	}

	if brew := findTool(paths, "brew"); brew != "" {
		cmd := exec.Command(brew, "--prefix")
		cmd.Env = withPath(paths)
		output, err := cmd.Output()
		prefix := strings.TrimSpace(string(output))
		if err == nil && filepath.IsAbs(prefix) {
			beadsBin := filepath.Join(prefix, "opt/beads/bin")
			doltBin := filepath.Join(prefix, "opt/dolt/bin")
			bd = findTool([]string{beadsBin}, "bd")
			if bd != "" && findTool([]string{doltBin}, "dolt") != "" {
				return bd, withPath(append([]string{doltBin, beadsBin}, paths...)), nil
			}
		}
	}

	return "", nil, errors.New("install bd and dolt and add both to PATH, or run 'brew install beads dolt'")
}

func findTool(paths []string, name string) string {
	for _, dir := range paths {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && info.Mode().IsRegular() && syscall.Access(path, 1) == nil {
			return path
		}
	}
	return ""
}

func forward(env, args []string) (int, error) {
	bd, env, err := beadsTools(env)
	if err != nil {
		return 0, err
	}
	return 0, syscall.Exec(bd, append([]string{bd}, args...), env)
}

func exitStatus(err error) (int, error) {
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		if status := exited.Sys().(syscall.WaitStatus); status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exited.ExitCode(), nil
	}
	return 0, err
}

type dependency struct {
	Target *string `json:"depends_on_id"`
	Kind   *string `json:"type"`
}

var escapeHTML = strings.NewReplacer("&", "&amp;", "'", "&#39;", "\"", "&quot;", "<", "&lt;", ">", "&gt;")

func mermaid(output string) error {
	titles := map[string]string{}
	var edges [][3]string
	reader := bufio.NewReader(strings.NewReader(output))
	for {
		line, err := reader.ReadString('\n')
		if line = strings.TrimSpace(line); line != "" {
			var issue struct {
				ID, Title, Status *string
				Dependencies      []dependency
			}
			if err := json.Unmarshal([]byte(line), &issue); err != nil {
				return err
			}
			if issue.ID == nil || issue.Title == nil || issue.Status == nil {
				return errors.New("bd export issue is missing id, title or status")
			}
			titles[*issue.ID] = *issue.Title + " (" + *issue.Status + ")"
			for _, dep := range issue.Dependencies {
				if dep.Target == nil || dep.Kind == nil {
					return errors.New("bd export dependency is missing depends_on_id or type")
				}
				if _, exists := titles[*dep.Target]; !exists {
					titles[*dep.Target] = *dep.Target
				}
				edges = append(edges, [3]string{*dep.Target, *issue.ID, *dep.Kind})
			}
		}
		if err != nil {
			break
		}
	}
	ids := make([]string, 0, len(titles))
	for id := range titles {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	nodes := map[string]int{}
	fmt.Println("flowchart TD")
	for i, id := range ids {
		nodes[id] = i
		title := strings.ReplaceAll(escapeHTML.Replace(id+": "+titles[id]), "\n", " ")
		fmt.Printf("  n%d[\"%s\"]\n", i, title)
	}
	slices.SortFunc(edges, func(a, b [3]string) int { return slices.Compare(a[:], b[:]) })
	for _, edge := range edges {
		label := escapeHTML.Replace(edge[2])
		arrow := "-. " + label + " .->"
		if edge[2] == "blocks" {
			arrow = "-->|" + label + "|"
		}
		fmt.Printf("  n%d %s n%d\n", nodes[edge[0]], arrow, nodes[edge[1]])
	}
	return nil
}
