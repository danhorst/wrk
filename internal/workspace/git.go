package workspace

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type failure struct {
	code, message, path string
	mismatches          []string
}

func (e failure) Error() string {
	if e.path == "" {
		return e.message
	}
	return e.message + " (" + e.path + ")"
}
func fail(code, message, path string) { panic(failure{code: code, message: message, path: path}) }
func recoverError(err *error) {
	if p := recover(); p != nil {
		if e, ok := p.(failure); ok {
			*err = e
			return
		}
		panic(p)
	}
}
func attempt[T any](f func() T) (result T, err error) { defer recoverError(&err); return f(), nil }
func check(err error) {
	if err != nil {
		fail("failed", "Could not access the filesystem. Inspect permissions and any preserved Git state.", "")
	}
}

type gitResult struct {
	stdout, stderr string
	status         int
}

func git(path string, args ...string) gitResult { return lockedGit(path, nil, args...) }
func lockedGit(path string, lock *os.File, args ...string) gitResult {
	prefix := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "worktree.guessRemote=false", "-c", "core.warnAmbiguousRefs=true", "-C", path}
	cmd := exec.Command("git", append(prefix, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") && !strings.HasPrefix(v, "LC_ALL=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_LFS_SKIP_SMUDGE=1", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	if lock != nil {
		cmd.ExtraFiles = []*os.File{lock}
	}
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	status := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			fail("failed", "Could not run Git. Check the Git installation.", path)
		}
		status = exit.ExitCode()
	}
	return gitResult{out.String(), stderr.String(), status}
}
func gitValue(path string, args ...string) string {
	r := git(path, args...)
	if r.status != 0 {
		fail("failed", "Git "+args[0]+" failed. Inspect the repository.", path)
	}
	return trimLine(r.stdout)
}
func trimLine(s string) string { return strings.TrimSuffix(s, "\n") }
func entry(path string) os.FileInfo {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		fail("failed", "Could not inspect this path. Check permissions.", path)
	}
	return info
}
func physical(path string) string {
	invalid := func() { fail("invalid_input", "An existing directory is required.", path) }
	if path == "" {
		invalid()
	}
	absolute := path
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		check(err)
		absolute = cwd + string(filepath.Separator) + path
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP) || strings.Contains(err.Error(), "too many links") {
			invalid()
		}
		fail("failed", "Could not resolve the directory. Check permissions.", path)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		invalid()
	}
	return resolved
}
func parents(path string) []string {
	var result []string
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		result = append(result, parent)
		path = parent
	}
	return result
}

type inode struct{ Dev, Ino uint64 }

func identity(info os.FileInfo) inode {
	stat := info.Sys().(*syscall.Stat_t)
	return inode{uint64(stat.Dev), stat.Ino}
}
func statIdentity(path string) inode { info, err := os.Stat(path); check(err); return identity(info) }

type checkout struct {
	root, common, admin, branch, head string
	location                          [3]inode
}

func (c *checkout) kind() string {
	if c.common == c.admin {
		return "main"
	}
	return "linked"
}
func discover(dir string) *checkout {
	return discoverCheckout(dir, true)
}

func discoverCheckout(dir string, requireFull bool) *checkout {
	stream, err := os.Open(dir)
	if err != nil {
		fail("failed", "Could not read the directory. Check permissions.", dir)
	}
	stream.Close()
	ancestry := append([]string{dir}, parents(dir)...)
	found := git(dir, "rev-parse", "--absolute-git-dir")
	if found.status != 0 {
		if strings.Contains(found.stderr, "not a git repository") {
			absent := true
			for _, p := range ancestry {
				if entry(filepath.Join(p, ".git")) != nil {
					absent = false
					break
				}
			}
			if absent {
				return nil
			}
		}
		fail("failed", "Git discovery failed. Inspect the .git marker and repository access.", dir)
	}
	if requireFull {
		validateFullRepository(dir)
	}
	root := physical(gitValue(dir, "rev-parse", "--show-toplevel"))
	admin := physical(trimLine(found.stdout))
	common := physical(gitValue(dir, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	return inspectCheckout(dir, ancestry, root, admin, common)
}

func validateFullRepository(dir string) {
	if gitValue(dir, "rev-parse", "--is-inside-work-tree", "--is-bare-repository", "--is-shallow-repository") != "true\nfalse\nfalse" {
		fail("invalid_input", "A full, nonbare Git worktree is required.", dir)
	}
	partial := git(dir, "config", "--get", "extensions.partialClone")
	promisor := git(dir, "config", "--type=bool", "--get-regexp", `^remote\..*\.promisor$`)
	if partial.status < 0 || partial.status > 1 || promisor.status < 0 || promisor.status > 1 {
		fail("failed", "Could not inspect Git repository configuration.", dir)
	}
	if partial.status == 0 {
		fail("invalid_input", "Partial Git repositories are unsupported.", dir)
	}
	for _, line := range strings.Split(promisor.stdout, "\n") {
		if strings.HasSuffix(line, " true") {
			fail("invalid_input", "Partial Git repositories are unsupported.", dir)
		}
	}
}

func inspectCheckout(dir string, ancestry []string, root, admin, common string) *checkout {
	rootFound := false
	for _, p := range ancestry {
		if p == root {
			rootFound = true
			break
		}
		marker := filepath.Join(p, ".git")
		if entry(marker) != nil {
			fail("conflict", "Git discovery passed over an invalid nested .git marker.", marker)
		}
	}
	if !rootFound {
		fail("conflict", "Git returned a worktree root outside the requested directory's ancestry.", dir)
	}
	validateCheckoutPointers(root, admin, common)
	sym := git(root, "symbolic-ref", "--quiet", "HEAD")
	if sym.status < 0 || sym.status > 1 {
		fail("failed", "Could not read the worktree HEAD.", root)
	}
	head := git(root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if head.status < 0 || head.status > 1 {
		fail("failed", "Could not resolve the worktree HEAD.", root)
	}
	ref := trimLine(sym.stdout)
	branch := ""
	if strings.HasPrefix(ref, "refs/heads/") {
		branch = strings.TrimPrefix(ref, "refs/heads/")
	}
	if head.status != 0 {
		local := git(root, "show-ref", "--verify", "--quiet", ref)
		if branch == "" || local.status != 1 || local.stderr != "" {
			fail("conflict", "Git HEAD does not resolve to an available commit.", root)
		}
	}
	return &checkout{root, common, admin, branch, strings.TrimSpace(head.stdout), [3]inode{statIdentity(root), statIdentity(admin), statIdentity(common)}}
}
func validateCheckoutPointers(root, admin, common string) {
	markerPath := filepath.Join(root, ".git")
	marker := entry(markerPath)
	if marker == nil || (!marker.Mode().IsRegular() && !marker.IsDir()) {
		fail("conflict", "The worktree has an invalid .git marker.", markerPath)
	}
	if admin != common {
		if filepath.Dir(admin) != filepath.Join(common, "worktrees") || !marker.Mode().IsRegular() {
			fail("conflict", "The linked worktree administration path is inconsistent.", admin)
		}
		pointer := filepath.Join(admin, "gitdir")
		info := entry(pointer)
		if info == nil || !info.Mode().IsRegular() {
			fail("conflict", "Missing or invalid Git administration pointer.", pointer)
		}
		content := safeRead(pointer, info, "Git administration pointer", "failed")
		edge := strings.TrimRight(string(content), "\r\n")
		if !filepath.IsAbs(edge) {
			edge = admin + string(filepath.Separator) + edge
		}
		backlink, err := filepath.EvalSymlinks(edge)
		if err != nil {
			fail("conflict", "The linked worktree backlink is broken.", edge)
		}
		if backlink != markerPath {
			fail("conflict", "The linked worktree backlink points elsewhere.", edge)
		}
	}
}

func requireCheckout(path string) *checkout {
	c := discover(physical(path))
	if c == nil {
		fail("invalid_input", "An existing Git worktree is required.", path)
	}
	return c
}
func stable(c *checkout) *checkout {
	current := requireCheckout(c.root)
	if c.common != current.common || c.admin != current.admin || c.location != current.location {
		fail("conflict", "The worktree changed during preparation. Inspect Git registration.", c.root)
	}
	return current
}

func alias(s string) string {
	if !utf8.ValidString(s) {
		data := []byte(s)
		for i, b := range data {
			if b >= 'A' && b <= 'Z' {
				data[i] = b + ('a' - 'A')
			}
		}
		return string(data)
	}
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(s)))
}

type registration struct {
	path, branch, head     string
	locked, prunable, bare bool
}

func registrationPath(path string, depth int) string {
	if depth > 255 {
		fail("conflict", "A Git worktree registration has a symbolic link loop.", path)
	}
	result, err := filepath.EvalSymlinks(path)
	if err == nil {
		return result
	}
	if errors.Is(err, syscall.ELOOP) || strings.Contains(err.Error(), "too many links") {
		fail("conflict", "A Git worktree registration has a symbolic link loop.", path)
	}
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		check(err)
	}
	dir := filepath.Dir(path)
	if link, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(link) {
			link = dir + "/" + link
		}
		return registrationPath(link, depth+1)
	}
	return filepath.Join(registrationPath(dir, depth+1), filepath.Base(path))
}
func registrations(c *checkout) []registration {
	records := listRegistrations(c.root)
	for i := range records {
		if records[i].bare {
			fail("conflict", "The Git worktree registrations are inconsistent.", c.root)
		}
		records[i].path = registrationPath(records[i].path, 0)
	}
	return records
}

func listRegistrations(root string) []registration {
	listing := git(root, "worktree", "list", "--porcelain", "-z")
	if listing.status != 0 {
		fail("failed", "Could not read Git worktree registrations.", root)
	}
	var records []registration
	for _, block := range strings.Split(listing.stdout, "\x00\x00") {
		if block == "" {
			continue
		}
		fields := map[string]string{}
		for _, f := range strings.Split(block, "\x00") {
			k, v, _ := strings.Cut(f, " ")
			fields[k] = v
		}
		path, ok := fields["worktree"]
		_, bare := fields["bare"]
		if !ok {
			fail("conflict", "The Git worktree registrations are inconsistent.", root)
		}
		branch, attached := fields["branch"]
		if attached && !strings.HasPrefix(branch, "refs/heads/") {
			fail("conflict", "A Git worktree has an invalid branch reference.", root)
		}
		if !filepath.IsAbs(path) {
			fail("conflict", "A Git worktree registration has a relative path.", path)
		}
		head := fields["HEAD"]
		if strings.Trim(head, "0") == "" {
			head = ""
		}
		_, locked := fields["locked"]
		_, prunable := fields["prunable"]
		records = append(records, registration{path, strings.TrimPrefix(branch, "refs/heads/"), head, locked, prunable, bare})
	}
	return records
}
func matching(c *checkout, records []registration) registration {
	var matches []registration
	for _, r := range records {
		if alias(r.path) == alias(c.root) {
			matches = append(matches, r)
		}
	}
	if len(matches) == 1 {
		r := matches[0]
		if r.path == c.root && r.branch == c.branch && r.head == c.head && !r.prunable {
			return r
		}
	}
	fail("conflict", "Git registration disagrees with the actual checkout. Inspect Git worktree list.", c.root)
	return registration{}
}
