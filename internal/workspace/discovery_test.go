package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverWorktrees(t *testing.T) {
	base := t.TempDir()
	project := filepath.Join(base, "project")
	outside := t.TempDir()
	linked := filepath.Join(outside, "linked with tab\tand newline\n")
	detached := filepath.Join(outside, "detached")
	moved := filepath.Join(outside, "moved")
	missingProject := filepath.Join(base, "missing")

	run := func(dir string, args ...string) {
		t.Helper()
		result := git(dir, args...)
		if result.status != 0 {
			t.Fatalf("git %q: %s", args, result.stderr)
		}
	}
	run(base, "init", "-b", "main", project)
	run(project, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "initial")
	run(project, "worktree", "add", "-b", "linked", linked)
	run(project, "worktree", "add", "--detach", detached)
	project = physical(project)
	linked = physical(linked)
	detached = physical(detached)
	moved = filepath.Join(physical(outside), filepath.Base(moved))
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(project, alias); err != nil {
		t.Fatal(err)
	}

	rows := DiscoverWorktrees([]string{project, alias, linked, missingProject})
	if len(rows) != 4 {
		t.Fatalf("expected three checkouts and one failure, got %+v", rows)
	}
	byPath := make(map[string]Worktree)
	for _, row := range rows {
		byPath[row.Path] = row
	}
	if row := byPath[missingProject]; !row.Failed || row.Valid() {
		t.Errorf("expected a repository failure, got %+v", row)
	}
	for path, branch := range map[string]string{project: "main", linked: "linked", detached: ""} {
		row := byPath[path]
		if row.Project != project || row.Branch != branch || row.Main != (path == project) || !row.Valid() {
			t.Errorf("incorrect row for %q: %+v", path, row)
		}
	}

	run(linked, "switch", "-c", "changed")
	if byPath[linked].Valid() {
		t.Error("old row is valid after its branch changed")
	}
	beforeMove := DiscoverWorktrees([]string{project})
	run(project, "worktree", "move", linked, moved)
	for _, row := range beforeMove {
		if row.Path == linked && row.Valid() {
			t.Error("old row is valid after its worktree moved")
		}
	}

	if err := os.Rename(detached, filepath.Join(physical(outside), "missing-detached")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, detached); err != nil {
		t.Fatal(err)
	}
	if byPath[detached].Valid() {
		t.Error("old row accepted a symlink to the source checkout")
	}
	rows = DiscoverWorktrees([]string{project})
	if len(rows) != 3 {
		t.Fatalf("expected three worktree rows, got %+v", rows)
	}
	for _, row := range rows {
		switch row.Path {
		case detached:
			if !row.Unavailable || row.Valid() {
				t.Errorf("expected unavailable detached worktree, got %+v", row)
			}
		case project, moved:
			if row.Unavailable || !row.Valid() {
				t.Errorf("expected valid worktree, got %+v", row)
			}
		default:
			t.Errorf("unexpected worktree %+v", row)
		}
	}
}

func TestDiscoverShallowWorktree(t *testing.T) {
	base := physical(t.TempDir())
	source := filepath.Join(base, "source")
	shallow := filepath.Join(base, "shallow")

	run := func(dir string, args ...string) {
		t.Helper()
		result := git(dir, args...)
		if result.status != 0 {
			t.Fatalf("git %q: %s", args, result.stderr)
		}
	}
	run(base, "init", "-b", "main", source)
	run(source, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "commit", "--allow-empty", "-m", "initial")
	run(base, "clone", "--depth=1", "file://"+source, shallow)
	if result := git(shallow, "rev-parse", "--is-shallow-repository"); result.stdout != "true\n" {
		t.Fatalf("expected a shallow clone, got %+v", result)
	}
	t.Setenv("GIT_DIR", filepath.Join(source, ".git"))
	t.Setenv("GIT_WORK_TREE", source)

	rows := DiscoverWorktrees([]string{shallow})
	if len(rows) != 1 || rows[0].Path != shallow || rows[0].Branch != "main" || !rows[0].Valid() {
		t.Fatalf("expected the shallow clone despite inherited Git overrides, got %+v", rows)
	}
}
