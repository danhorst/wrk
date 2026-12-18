package workspace

import (
	"os"
	"path/filepath"
	"strings"
)

func validateExpectedPath(path string) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
		fail("invalid_input", "Specify an absolute physical path without redundant components.", path)
	}
}

func validateExpectedBranch(dir, branch string) {
	// The full ref form checks syntax without expanding checkout shorthand or
	// depending on the state of the repository that will be inspected.
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "-") ||
		strings.ContainsRune(branch, 0) {
		fail("invalid_input", "Specify a valid, exact local branch name.", "")
	}
	result := git(dir, "check-ref-format", "refs/heads/"+branch)
	if result.status < 0 || result.status > 1 {
		fail("failed", "Git could not check the expected branch name.", dir)
	}
	if result.status == 1 {
		fail("invalid_input", "Specify a valid, exact local branch name.", "")
	}
}

func validateExpectedID(id string) {
	if !uuidPattern.MatchString(id) {
		fail("invalid_input", "Specify a lowercase UUIDv4 for each expected ID.", "")
	}
}

func verify(opts map[string]string) outcome {
	path, branch := opts["--path"], opts["--branch"]
	want := ids{opts["--repository-id"], opts["--workspace-id"]}
	validateExpectedPath(path)
	validateExpectedID(want.Repository)
	validateExpectedID(want.Workspace)
	cwd, err := os.Getwd()
	check(err)
	validateExpectedBranch(cwd, branch)

	actual, err := attempt(func() outcome { return context(nil) })
	if err != nil {
		if err.(failure).code == "invalid_input" {
			fail("conflict", "The current directory is not in a supported Git worktree.", cwd)
		}
		panic(err)
	}
	var actualPath, actualBranch string
	if c := actual.checkout; c != nil {
		actualPath = c.root
		if c.head != "" {
			actualBranch = c.branch
		}
	}
	var differences []string
	if actualPath != path {
		differences = append(differences, "path")
	}
	if actualBranch != branch {
		differences = append(differences, "branch")
	}
	if actual.ids.Repository != want.Repository {
		differences = append(differences, "repository_id")
	}
	if actual.ids.Workspace != want.Workspace {
		differences = append(differences, "workspace_id")
	}
	if len(differences) > 0 {
		failMismatch(differences...)
	}
	actual.result = "matched"
	return actual
}

func registerGuarded(path string, opts map[string]string) outcome {
	common, branch := opts["--expect-common-dir"], opts["--expect-branch"]
	repository, expectRepository := opts["--expect-repository-id"]
	validateExpectedPath(path)
	validateExpectedPath(common)
	if expectRepository {
		validateExpectedID(repository)
	}
	cwd, err := os.Getwd()
	check(err)
	validateExpectedBranch(cwd, branch)

	inspect := func() *checkout {
		c, err := attempt(func() *checkout { return requireCheckout(path) })
		if err != nil {
			if err.(failure).code == "invalid_input" {
				fail("conflict", "The expected worktree is unavailable or unsupported.", path)
			}
			panic(err)
		}
		if c.root != path || c.common != common || c.branch != branch || c.head == "" {
			fail("conflict", "The worktree root, repository, or attached branch disagrees with the registration guards.", path)
		}
		return c
	}
	read := func(c *checkout) ids {
		current := readRegistration(c)
		if expectRepository && current.Repository != repository {
			failMismatch("repository_id")
		}
		return current
	}

	c := inspect()
	read(c)
	lock := acquire(c)
	defer lock.Close()

	current := inspect()
	if c.admin != current.admin || c.location != current.location {
		fail("conflict", "The worktree changed during registration. Inspect Git registration.", path)
	}
	return publishRegistration(current, read(current))
}
