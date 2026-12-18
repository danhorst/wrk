package interactive

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNames(t *testing.T) {
	cases := []struct {
		sanitize    func(string) string
		input, want string
	}{
		{branchName, "feature/foo", "feature-foo"},
		{branchName, "feature foo!bar", "feature-foo-bar"},
		{branchName, "feature.foo_bar-1", "feature.foo_bar-1"},
		{sessionLabel, "feature-foo.bar", "feature_foo_bar"},
		{sessionLabel, "feature123", "feature123"},
	}
	for _, test := range cases {
		if got := test.sanitize(test.input); got != test.want {
			t.Errorf("%q became %q, want %q", test.input, got, test.want)
		}
	}
}

func TestCanonDir(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := canonDir(link); got != want {
		t.Errorf("canonDir(link) = %q, want %q", got, want)
	}
	missing := filepath.Join(dir, "missing")
	if got := canonDir(missing + "/"); got != missing {
		t.Errorf("canonDir(missing) = %q, want %q", got, missing)
	}
}

func TestRows(t *testing.T) {
	for i, glyph := range []string{"x", "◇", "◐", "◆", "●", "✖"} {
		if got := glyphRank(glyph); got != i {
			t.Errorf("rank of %s = %d, want %d", glyph, got, i)
		}
	}
	a := app{rows: []row{
		{key: "web-a", project: "web", branch: "branch-a", label: "label-a", glyph: "◇"},
		{key: "web-b", project: "web", branch: "branch-b", label: "label-b", glyph: "◆"},
		{key: "other-a", project: "other", glyph: "✖"},
	}}
	if got := a.indicator("web"); got != "◆" {
		t.Errorf("web indicator = %q", got)
	}
	if got := a.indicator("missing"); got != " " {
		t.Errorf("missing indicator = %q", got)
	}
	matches := a.sessions("web")
	if len(matches) != 2 || matches[0].key != "web-a" || matches[0].label != "label-a" {
		t.Errorf("web sessions = %+v", matches)
	}
	if got := a.sessions("missing"); len(got) != 0 {
		t.Errorf("missing sessions = %+v", got)
	}
	for _, test := range []struct{ branch, glyph, want string }{
		{"feature_foo", "◆", "◆"}, {"feature/foo", "●", "●"}, {"other", "◆", " "},
	} {
		a.rows = []row{{key: "session", project: "wrk-repo", branch: test.branch, glyph: test.glyph}}
		if got := a.worktreeInd("someorg/repo", "feature/foo"); got != test.want {
			t.Errorf("branch %q yielded glyph %q, want %q", test.branch, got, test.want)
		}
	}
}

func TestResolveWorktree(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, test := range []struct {
		branch        string
		local, remote bool
	}{
		{branch: "newbranch"}, {branch: "existingbranch", local: true},
		{branch: "feature/foo"}, {branch: "feature/bar", remote: true},
	} {
		t.Run(test.branch, func(t *testing.T) {
			dir := t.TempDir()
			origin, project := filepath.Join(dir, "origin.git"), filepath.Join(dir, "project")
			run := func(args ...string) {
				t.Helper()
				if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %s: %v", args, out, err)
				}
			}
			run("init", "--quiet", "--bare", origin)
			run("clone", "--quiet", origin, project)
			run("-C", project, "config", "user.email", "test@example.com")
			run("-C", project, "config", "user.name", "Test")
			run("-C", project, "checkout", "--quiet", "-b", "main")
			run("-C", project, "commit", "--quiet", "--allow-empty", "-m", "init")
			run("-C", project, "push", "--quiet", "origin", "main")
			if test.local || test.remote {
				run("-C", project, "branch", test.branch)
			}
			if test.remote {
				run("-C", project, "push", "--quiet", "origin", test.branch)
				run("-C", project, "branch", "-D", test.branch)
			}
			var err error
			absolute, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatal(err)
			}
			a := app{worktrees: filepath.Join(absolute, "worktrees")}
			target, err := a.resolveWorktree(project, "proj", test.branch)
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(a.worktrees, "proj", branchName(test.branch))
			if target != want {
				t.Errorf("worktree = %q, want %q", target, want)
			}
			if got := gitOutput(target, "branch", "--show-current"); got != test.branch {
				t.Errorf("current branch = %q, want %q", got, test.branch)
			}
			if test.remote {
				if got := gitOutput(target, "rev-parse", "--abbrev-ref", test.branch+"@{upstream}"); got != "origin/"+test.branch {
					t.Errorf("upstream = %q", got)
				}
			}
		})
	}
}
