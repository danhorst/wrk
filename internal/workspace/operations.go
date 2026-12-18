package workspace

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type outcome struct {
	result   string
	checkout *checkout
	ids      ids
}

func destination(value string) string {
	if !filepath.IsAbs(value) {
		fail("invalid_input", "The worktree destination must be an absolute path.", value)
	}
	current := "/"
	var parts []string
	for _, part := range strings.Split(value, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	for i, part := range parts {
		if part == ".." {
			current = filepath.Dir(current)
			continue
		}
		child := filepath.Join(current, part)
		if info := entry(current); info != nil {
			if !info.IsDir() {
				fail("conflict", "A destination ancestor is not a directory.", current)
			}
			names, err := os.ReadDir(current)
			check(err)
			for _, name := range names {
				if name.Name() != part && alias(name.Name()) == alias(part) {
					fail("conflict", "A case or Unicode alias already exists at the destination.", child)
				}
			}
		}
		if info := entry(child); info != nil && info.Mode()&os.ModeSymlink != 0 {
			if i == len(parts)-1 {
				fail("conflict", "The worktree destination is a symbolic link.", child)
			}
			target, err := filepath.EvalSymlinks(child)
			if err != nil {
				fail("conflict", "A destination ancestor has an invalid symbolic link.", child)
			}
			child = target
		}
		current = child
	}
	return current
}
func validateDestination(path string, c *checkout, records []registration) {
	forbidden := map[string]bool{alias(c.common): true, alias(c.admin): true}
	for _, r := range records {
		forbidden[alias(r.path)] = true
	}
	ancestors := parents(path)
	for _, p := range append([]string{path}, ancestors...) {
		if forbidden[alias(p)] {
			fail("conflict", "The destination lies in a Git worktree or administration directory.", path)
		}
	}
	for _, part := range strings.Split(path, "/") {
		if alias(part) == ".git" {
			fail("conflict", "The destination lies in Git administration data.", path)
		}
	}
	for _, parent := range ancestors {
		if entry(parent) == nil {
			continue
		}
		containing, err := attempt(func() *checkout { return discover(parent) })
		if err != nil {
			if err.(failure).code == "invalid_input" {
				fail("conflict", "A destination ancestor lies in a Git worktree or administration directory.", parent)
			}
			panic(err)
		}
		if containing != nil {
			fail("conflict", "The destination is nested inside an existing Git worktree.", path)
		}
		break
	}
}
func branchExists(c *checkout, branch string, records []registration) bool {
	if branch == "" || strings.HasPrefix(branch, "-") || strings.Contains(branch, "@{-") {
		fail("invalid_input", "Specify an exact local branch name.", c.root)
	}
	result := git(c.root, "check-ref-format", "--branch", branch)
	if result.status != 0 || trimLine(result.stdout) != branch {
		fail("invalid_input", "Specify a valid, exact local branch name.", c.root)
	}
	refs := gitValue(c.root, "for-each-ref", "--format=%(refname)", "refs/heads")
	occupied := map[string]bool{}
	for _, ref := range strings.Split(refs, "\n") {
		if ref != "" {
			occupied[strings.TrimPrefix(ref, "refs/heads/")] = true
		}
	}
	exists := occupied[branch]
	for _, r := range records {
		if r.branch != "" {
			occupied[r.branch] = true
		}
	}
	request := strings.Split(branch, "/")
	for other := range occupied {
		if other == branch {
			continue
		}
		parts := strings.Split(other, "/")
		for i := 0; i <= min(len(request), len(parts)); i++ {
			if i == len(request) || i == len(parts) {
				fail("conflict", "The local branch namespace conflicts with the requested name.", c.root)
			}
			if request[i] == parts[i] {
				continue
			}
			if alias(request[i]) == alias(parts[i]) {
				fail("conflict", "A local branch has a case or Unicode alias of the requested name.", c.root)
			}
			break
		}
	}
	return exists
}
func commit(c *checkout, ref string, exact bool) string {
	if ref == "" || strings.Contains(ref, "@{-") {
		fail("invalid_input", "Specify a locally resolvable commit as the creation base.", c.root)
	}
	r := git(c.root, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if r.status != 0 || (!exact && strings.Contains(r.stderr, "is ambiguous")) {
		fail("invalid_input", "Could not resolve a local commit. Inspect the requested ref and local objects.", c.root)
	}
	return strings.TrimSpace(r.stdout)
}
func reusable(path, branch string, source *checkout, records []registration, repository string) outcome {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		fail("conflict", "The destination already exists.", path)
	}
	c, inspectErr := attempt(func() *checkout { return requireCheckout(path) })
	if inspectErr != nil && inspectErr.(failure).code != "invalid_input" {
		panic(inspectErr)
	}
	if c == nil || c.root != path || c.common != source.common || c.branch != branch || c.head == "" {
		fail("conflict", "The existing destination is not the requested attached worktree.", path)
	}
	matching(c, records)
	for _, r := range records {
		if r.branch == branch && r.path != path {
			fail("conflict", "The branch is also checked out elsewhere. Inspect Git worktree list.", path)
		}
	}
	ids := identities(c)
	if ids.Repository != repository || ids.Workspace == "" {
		fail("conflict", "The existing worktree is unmanaged. Inspect it before explicit registration.", path)
	}
	return outcome{"reused", c, ids}
}
func ensure(opts map[string]string) outcome {
	source := requireCheckout(opts["--repo"])
	lock := acquire(source)
	defer lock.Close()
	source = stable(source)
	records := registrations(source)
	matching(source, records)
	if source.branch == "" || source.head == "" {
		fail("invalid_input", "Ensure requires an attached source branch with a commit.", source.root)
	}
	repository := identities(source).Repository
	branch := opts["--branch"]
	exists := branchExists(source, branch, records)
	rawPath := opts["--path"]
	path := destination(rawPath)
	if entry(path) != nil {
		return reusable(path, branch, source, records, repository)
	}
	validateDestination(path, source, records)
	for _, r := range records {
		if r.branch == branch {
			fail("conflict", "The requested branch is checked out elsewhere. Inspect Git worktree list.", path)
		}
	}
	base, hasBase := opts["--base"]
	args := []string{"worktree", "add"}
	var oid, ref string
	if exists {
		if hasBase {
			fail("conflict", "A creation base cannot be supplied for an existing free branch.", path)
		}
		oid = commit(source, "refs/heads/"+branch, true)
		ref = branch
	} else {
		if !hasBase {
			fail("invalid_input", "A locally resolvable --base is required for a new branch.", path)
		}
		oid = commit(source, base, false)
		args = append(args, "--no-track", "-b", branch)
		ref = oid
	}
	check(os.MkdirAll(filepath.Dir(path), 0777))
	if destination(rawPath) != path || entry(path) != nil {
		fail("conflict", "The destination changed during preparation. Inspect the path.", path)
	}
	added := lockedGit(source.root, lock, append(args, "--", path, ref)...)
	if added.status != 0 {
		code := "failed"
		if strings.Contains(added.stderr, "already") {
			code = "conflict"
		}
		fail(code, "Git worktree creation failed. Inspect Git worktree list, the branch, and the destination.", path)
	}
	c := requireCheckout(path)
	if c.root != path || c.common != source.common || c.kind() != "linked" || c.branch != branch || c.head != oid {
		fail("conflict", "The new checkout disagrees with the request. Inspect the preserved Git worktree.", path)
	}
	matching(c, registrations(stable(source)))
	if identities(c) != (ids{Repository: repository}) {
		fail("conflict", "Identity changed during creation. Inspect the new worktree and its metadata.", path)
	}
	return outcome{"created", c, assign(c, repository)}
}
func register(opts map[string]string) outcome {
	path := opts["--repo"]
	if _, guarded := opts["--expect-common-dir"]; guarded {
		return registerGuarded(path, opts)
	}
	path = physical(path)
	c := requireCheckout(path)
	if c.root != path {
		fail("invalid_input", "Registration requires the exact worktree root.", path)
	}
	lock := acquire(c)
	defer lock.Close()
	c = stable(c)
	return publishRegistration(c, readRegistration(c))
}
func readRegistration(c *checkout) ids {
	record := matching(c, registrations(c))
	current := identities(c)
	if current.Workspace == "" && (record.locked || entry(filepath.Join(c.admin, "locked")) != nil) {
		fail("conflict", "The unmanaged Git worktree is locked. Inspect the lock before registration.", c.root)
	}
	return current
}
func publishRegistration(c *checkout, ids ids) outcome {
	if ids.Workspace != "" {
		return outcome{"already_registered", c, ids}
	}
	return outcome{"registered", c, assign(c, ids.Repository)}
}
func context(opts map[string]string) outcome {
	path, ok := opts["--repo"]
	if !ok {
		var err error
		path, err = os.Getwd()
		check(err)
	}
	c := discover(physical(path))
	if c == nil {
		return outcome{result: "not_in_repository"}
	}
	matching(c, registrations(c))
	return outcome{"context", c, identities(c)}
}
func cleanupCandidate(sourcePath, candidatePath string) (*checkout, *checkout, string) {
	source := requireCheckout(sourcePath)
	candidate := requireCheckout(candidatePath)
	absolute, err := filepath.Abs(candidatePath)
	check(err)
	if candidate.root != absolute || candidate.kind() != "linked" || source.kind() != "main" || source.root != physical(sourcePath) || candidate.common != source.common || candidate.branch == "" || candidate.head == "" {
		fail("conflict", "The cleanup target is not a linked branch of the selected source.", candidatePath)
	}
	records := registrations(source)
	matching(source, records)
	registration := matching(candidate, records)
	for _, r := range records {
		if r.branch == candidate.branch && r.path != candidate.root {
			fail("conflict", "The cleanup branch is also checked out in another worktree.", candidatePath)
		}
	}
	identities(source)
	ids := identities(candidate)
	if ids.Workspace != "" || registration.locked || entry(filepath.Join(candidate.admin, "locked")) != nil {
		fail("conflict", "The cleanup target is managed or locked.", candidatePath)
	}
	marker := statIdentity(filepath.Join(candidate.root, ".git"))
	evidence := []any{[]byte(source.root), []byte(source.common), source.location, []byte(candidate.root), []byte(candidate.admin), candidate.location, marker, []byte(candidate.branch), candidate.head, ids}
	serialized, err := json.Marshal(evidence)
	check(err)
	return source, candidate, fmt.Sprintf("%x", sha256.Sum256(serialized))
}

// CheckCleanup checks whether a linked worktree is eligible for cleanup and
// returns the branch and evidence token for the selection.
func CheckCleanup(source, target string) (branch, token string, err error) {
	defer recoverError(&err)
	_, candidate, token := cleanupCandidate(source, target)
	return candidate.branch, token, nil
}

// RemoveCleanup rechecks a selection under the preparation lock before asking
// Git to remove the worktree and delete its merged branch.
func RemoveCleanup(sourcePath, target, branch, token string) (err error) {
	defer recoverError(&err)
	source := requireCheckout(sourcePath)
	lock := acquire(source)
	defer lock.Close()
	current, candidate, currentToken := cleanupCandidate(sourcePath, target)
	if source.common != current.common || source.location != current.location || candidate.branch != branch || currentToken != token {
		fail("conflict", "The cleanup target changed after selection.", target)
	}
	if lockedGit(source.root, lock, "worktree", "remove", "--", candidate.root).status != 0 {
		fail("failed", "Git refused normal worktree removal. Inspect the preserved checkout.", candidate.root)
	}
	deleted, err := attempt(func() bool { return lockedGit(source.root, lock, "branch", "-d", "--", branch).status == 0 })
	if err != nil || !deleted {
		fmt.Fprintf(os.Stderr, "Note: branch %q not deleted. Inspect its merge state.\n", branch)
	}
	return nil
}
