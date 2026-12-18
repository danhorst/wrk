package beads

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeTool(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestBeadsToolsPrefersPATH(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	t.Setenv("PATH", strings.Join([]string{".", bin, "relative/bin", ""}, string(os.PathListSeparator)))
	bd := filepath.Join(bin, "bd")
	writeTool(t, bd, "exit 0")
	writeTool(t, filepath.Join(bin, "dolt"), "exit 0")
	marker := filepath.Join(root, "brew-called")
	writeTool(t, filepath.Join(bin, "brew"), `: > "$BREW_MARKER"; exit 1`)
	t.Setenv("BREW_MARKER", marker)

	got, env, err := beadsTools(childEnv())
	if err != nil || got != bd || !slices.Contains(env, "PATH="+bin) {
		t.Fatalf("beadsTools returned %q and error %v", got, err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("brew was invoked or marker could not be checked: %v", err)
	}
}

func TestBeadsToolsUsesCompleteHomebrewPair(t *testing.T) {
	bin := t.TempDir()
	prefix := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("TEST_BREW_PREFIX", prefix)
	writeTool(t, filepath.Join(bin, "brew"), `[ "$1" = --prefix ] && printf '%s\n' "$TEST_BREW_PREFIX"`)
	writeTool(t, filepath.Join(bin, "bd"), "exit 0")
	beadsBin := filepath.Join(prefix, "opt/beads/bin")
	doltBin := filepath.Join(prefix, "opt/dolt/bin")
	bd := filepath.Join(beadsBin, "bd")
	writeTool(t, bd, "exit 0")
	writeTool(t, filepath.Join(doltBin, "dolt"), "exit 0")

	got, env, err := beadsTools(childEnv())
	wantPath := "PATH=" + strings.Join([]string{doltBin, beadsBin, bin}, string(os.PathListSeparator))
	if err != nil || got != bd || !slices.Contains(env, wantPath) {
		t.Fatalf("beadsTools returned %q and error %v", got, err)
	}
}

func TestBeadsPreflightWithoutTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := filepath.Join(t.TempDir(), "workspaces")
	t.Setenv("BEADS_WORKSPACES", root)
	if status, err := run([]string{"--help"}); status != 0 || err != nil {
		t.Fatalf("help returned status %d and error %v", status, err)
	}
	_, err := run([]string{"new", "--actor", "test", "init"})
	if err == nil || !strings.Contains(err.Error(), "brew install beads dolt") {
		t.Fatalf("init returned error %v", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("init created the workspace root or it could not be checked: %v", err)
	}
	store := filepath.Join(root, "existing", ".beads")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "metadata.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, err := run([]string{"existing", "--actor", "test", "--resolve-store"}); status != 0 || err != nil {
		t.Fatalf("resolve-store returned status %d and error %v", status, err)
	}
}
