package workspace

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func initVerifyFixture(t *testing.T) string {
	t.Helper()
	dir := physical(t.TempDir())
	requireFixtureGit(t, dir, "init", "-b", "main")
	requireFixtureGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
		"-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "initial")
	return dir
}

func requireFixtureGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if result := git(dir, args...); result.status != 0 {
		t.Fatalf("git %q: %s", args, result.stderr)
	}
}

func requireOperationFailure(t *testing.T, op func() outcome, code string, differences ...string) {
	t.Helper()
	result, err := attempt(op)
	problem, ok := err.(failure)
	if !ok || problem.code != code || !slices.Equal(problem.mismatches, differences) {
		t.Fatalf("got result %+v and error %#v, want %s %q", result, err, code, differences)
	}
}

func TestVerifyAssignment(t *testing.T) {
	dir := initVerifyFixture(t)
	registered := register(map[string]string{"--repo": dir})
	subdir := filepath.Join(dir, "sub")
	if err := os.Mkdir(subdir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(subdir)
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "absent"))
	t.Setenv("GIT_WORK_TREE", t.TempDir())

	opts := map[string]string{
		"--path": dir, "--branch": "main",
		"--repository-id": registered.ids.Repository, "--workspace-id": registered.ids.Workspace,
	}
	result := verify(opts)
	if result.result != "matched" || result.ids != registered.ids || result.checkout.root != dir {
		t.Fatalf("unexpected successful verification: %+v", result)
	}

	other := maps.Clone(opts)
	other["--path"] = filepath.Join(dir, "absent")
	other["--branch"] = "different"
	other["--repository-id"] = uuid()
	other["--workspace-id"] = uuid()
	requireOperationFailure(t, func() outcome { return verify(other) }, "conflict", "path", "branch", "repository_id", "workspace_id")

	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	other = maps.Clone(opts)
	other["--path"] = alias
	requireOperationFailure(t, func() outcome { return verify(other) }, "conflict", "path")

	other = maps.Clone(opts)
	other["--branch"] = "@{-1}"
	requireOperationFailure(t, func() outcome { return verify(other) }, "invalid_input")

	unborn := physical(t.TempDir())
	requireFixtureGit(t, unborn, "init", "-b", "main")
	t.Chdir(unborn)
	other = maps.Clone(opts)
	other["--path"] = unborn
	requireOperationFailure(t, func() outcome { return verify(other) }, "conflict", "branch", "repository_id", "workspace_id")
}

func TestGuardedRegister(t *testing.T) {
	dir := initVerifyFixture(t)
	target := filepath.Join(physical(t.TempDir()), "native")
	requireFixtureGit(t, dir, "worktree", "add", "-b", "native", target)
	c := requireCheckout(target)
	opts := map[string]string{
		"--repo": target, "--expect-common-dir": c.common, "--expect-branch": "native",
	}
	for _, key := range []string{"--repo", "--expect-common-dir", "--expect-branch", "--expect-repository-id"} {
		t.Run(key, func(t *testing.T) {
			other := maps.Clone(opts)
			switch key {
			case "--repo":
				subdir := filepath.Join(target, "subdir")
				if err := os.Mkdir(subdir, 0755); err != nil {
					t.Fatal(err)
				}
				other[key] = subdir
			case "--expect-common-dir":
				other[key] = filepath.Join(dir, "absent")
			case "--expect-branch":
				other[key] = "wrong"
			case "--expect-repository-id":
				other[key] = uuid()
			}
			var differences []string
			if key == "--expect-repository-id" {
				differences = []string{"repository_id"}
			}
			requireOperationFailure(t, func() outcome { return register(other) }, "conflict", differences...)
			for _, admin := range []string{c.common, c.admin} {
				if entry(filepath.Join(admin, "wrk")) != nil {
					t.Fatalf("guard failure created metadata under %q", admin)
				}
			}
		})
	}

	result := register(opts)
	if result.result != "registered" || !uuidPattern.MatchString(result.ids.Repository) || !uuidPattern.MatchString(result.ids.Workspace) {
		t.Fatalf("unexpected registration: %+v", result)
	}
	opts["--expect-repository-id"] = result.ids.Repository
	repeated := register(opts)
	if repeated.result != "already_registered" || repeated.ids != result.ids {
		t.Fatalf("unexpected repeated registration: %+v", repeated)
	}
	opts["--expect-branch"] = "main"
	requireOperationFailure(t, func() outcome { return register(opts) }, "conflict")
}

func TestGuardedRegisterRechecksAfterPreflight(t *testing.T) {
	dir := initVerifyFixture(t)
	target := filepath.Join(physical(t.TempDir()), "native")
	requireFixtureGit(t, dir, "worktree", "add", "-b", "native", target)
	c := requireCheckout(target)

	// Change the branch after Git snapshots the registrations for preflight.
	// The stale snapshot still agrees with preflight's checkout observations.
	// A second checkout inspection under the lock must catch the change.
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	wrapper := `#!/bin/sh
case "$*" in
  *" worktree list --porcelain -z")
    if [ ! -f "$WRK_TEST_RACE_MARKER" ]; then
      "$WRK_TEST_REAL_GIT" "$@" || exit $?
      touch "$WRK_TEST_RACE_MARKER" || exit $?
      "$WRK_TEST_REAL_GIT" -C "$WRK_TEST_TARGET" switch -q -c changed
      exit $?
    fi
esac
exec "$WRK_TEST_REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WRK_TEST_REAL_GIT", realGit)
	t.Setenv("WRK_TEST_RACE_MARKER", filepath.Join(bin, "changed"))
	t.Setenv("WRK_TEST_TARGET", target)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	opts := map[string]string{
		"--repo": target, "--expect-common-dir": c.common, "--expect-branch": "native",
	}
	requireOperationFailure(t, func() outcome { return register(opts) }, "conflict")
	if entry(filepath.Join(c.common, "wrk", "preparation.lock")) == nil {
		t.Fatal("registration did not advance beyond preflight to lock acquisition")
	}
	if current := requireCheckout(target); current.branch != "changed" || identities(current) != (ids{}) {
		t.Fatalf("unexpected checkout state after conflict: %+v", current)
	}
}
