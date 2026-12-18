package skill

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fixture(t *testing.T) (string, func() (string, error)) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	for _, key := range profileVariables {
		t.Setenv(key, "")
		must(t, os.Unsetenv(key))
	}
	path := filepath.Join(t.TempDir(), "wrk with spaces")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$WRK_TEST_LOG"
if [ -t 0 ] || read -r unexpected; then exit 10; fi
if [ -n "$WRK_TEST_DELAY" ]; then sleep "$WRK_TEST_DELAY"; fi
case "$*" in
 --version) printf 'wrk %s\n' "${WRK_TEST_VERSION:-2.6.0}" ;;
 '--capabilities --json') printf '{"schema_version":%s,"operation":"capabilities","result":"capabilities","ok":true,"repository":null,"workspace":null,"error":null,"runtime_setup":false,"operations":["ensure","context","register"]%s}\n' "${WRK_TEST_SCHEMA:-1}" "$WRK_TEST_FEATURES" ;;
 *) exit 9 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WRK_TEST_LOG", filepath.Join(filepath.Dir(path), "probes"))
	t.Setenv("WRK_TEST_VERSION", "")
	t.Setenv("WRK_TEST_SCHEMA", "")
	t.Setenv("WRK_TEST_FEATURES", "")
	t.Setenv("WRK_TEST_DELAY", "")
	return root, func() (string, error) { return path, nil }
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func emptyHome(t *testing.T, home string) {
	t.Helper()
	entries, err := os.ReadDir(home)
	must(t, err)
	if len(entries) != 0 {
		t.Fatalf("home contains %v", entries)
	}
}

func probeLog(t *testing.T, want string) {
	t.Helper()
	got, err := os.ReadFile(os.Getenv("WRK_TEST_LOG"))
	must(t, err)
	if string(got) != want {
		t.Fatalf("probes: got %q, want %q", got, want)
	}
}

func TestStableSkillLinks(t *testing.T) {
	home, binary := fixture(t)
	root := t.TempDir()
	keg := filepath.Join(root, "candidate keg")
	stable := filepath.Join(root, "opt")
	must(t, os.MkdirAll(filepath.Join(keg, name), 0o755))
	must(t, os.WriteFile(filepath.Join(keg, name, "SKILL.md"), []byte("packaged"), 0o644))
	must(t, os.Symlink(keg, stable))
	must(t, run([]string{"check"}, stable, nil, binary))
	emptyHome(t, home)
	for _, harness := range []string{"codex", "claude", "copilot", "codex"} {
		must(t, run([]string{"install", harness}, stable, nil, binary))
		if !ownedLink(filepath.Join(home, "."+harness, "skills", name), filepath.Join(stable, name)) {
			t.Fatalf("missing stable link for %s", harness)
		}
	}
	newKeg := filepath.Join(root, "new keg")
	must(t, os.Rename(keg, newKeg))
	must(t, os.Remove(stable))
	must(t, os.Symlink(newKeg, stable))
	got, err := os.ReadFile(filepath.Join(home, ".codex", "skills", name, "SKILL.md"))
	must(t, err)
	if string(got) != "packaged" {
		t.Fatalf("got %q", got)
	}
}

func TestSkillOwnership(t *testing.T) {
	home, binary := fixture(t)
	root := t.TempDir()
	target := filepath.Join(root, name)
	must(t, os.Mkdir(target, 0o755))
	must(t, os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("packaged"), 0o644))
	codex := filepath.Join(home, ".codex", "skills", name)
	claude := filepath.Join(home, ".claude", "skills", name)
	copilot := filepath.Join(home, ".copilot", "skills", name)
	must(t, os.MkdirAll(claude, 0o755))
	must(t, os.WriteFile(filepath.Join(claude, "SKILL.md"), []byte("personal"), 0o644))
	must(t, os.MkdirAll(filepath.Dir(copilot), 0o755))
	must(t, os.Symlink("/unrelated", copilot))
	for _, harness := range []string{"claude", "copilot", "codex"} {
		must(t, run([]string{"install", harness}, root, nil, binary))
	}
	must(t, os.RemoveAll(target))
	if err := run([]string{"install", "codex"}, root, nil, binary); err == nil || !strings.Contains(err.Error(), "packaged skill is missing") {
		t.Fatalf("missing skill: %v", err)
	}
	for _, harness := range []string{"codex", "claude", "copilot", "codex"} {
		must(t, run([]string{"uninstall", harness}, root, nil, func() (string, error) {
			t.Fatal("uninstall probed executable")
			return "", nil
		}))
	}
	if _, err := os.Lstat(codex); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned dangling link remains: %v", err)
	}
	if !ownedLink(copilot, "/unrelated") {
		t.Fatal("unrelated link changed")
	}
	got, err := os.ReadFile(filepath.Join(claude, "SKILL.md"))
	must(t, err)
	if string(got) != "personal" {
		t.Fatalf("unrelated directory changed: %q", got)
	}
}

func TestStandaloneMaterialization(t *testing.T) {
	home, binary := fixture(t)
	must(t, run([]string{"check"}, "", []byte("first"), binary))
	emptyHome(t, home)
	must(t, run([]string{"install", "codex"}, "", []byte("first"), binary))
	must(t, run([]string{"install", "claude"}, "", []byte("second"), binary))
	link := filepath.Join(home, ".codex", "skills", name, "SKILL.md")
	got, err := os.ReadFile(link)
	must(t, err)
	if string(got) != "second" {
		t.Fatalf("got %q", got)
	}
	must(t, os.WriteFile(link, []byte("personal"), 0o644))
	if err := run([]string{"install", "codex"}, "", []byte("third"), binary); err == nil {
		t.Fatal("expected edited skill to be preserved")
	}
	got, err = os.ReadFile(link)
	must(t, err)
	if string(got) != "personal" {
		t.Fatalf("edited skill changed: %q", got)
	}
}

func TestIncompatibleProbes(t *testing.T) {
	for _, version := range []string{"2.5.1", "2.6.0+dev.abcdef"} {
		t.Run(version, func(t *testing.T) {
			home, binary := fixture(t)
			t.Setenv("WRK_TEST_VERSION", version)
			err := run([]string{"install", "codex"}, "", []byte("skill"), binary)
			if err == nil || !strings.Contains(err.Error(), "packaged release of wrk 2.6.0") {
				t.Fatalf("got %v", err)
			}
			probeLog(t, "--version\n")
			emptyHome(t, home)
		})
	}
	for _, schema := range []string{"1.0", "2"} {
		t.Run(schema, func(t *testing.T) {
			home, binary := fixture(t)
			t.Setenv("WRK_TEST_SCHEMA", schema)
			err := run([]string{"install", "codex"}, "", []byte("skill"), binary)
			if err == nil || !strings.Contains(err.Error(), "did not advertise workspace protocol 1") {
				t.Fatalf("got %v", err)
			}
			probeLog(t, "--version\n--capabilities --json\n")
			emptyHome(t, home)
		})
	}
}

func TestSharedDeadline(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_DELAY", "3")
	path, err := binary()
	must(t, err)
	if err := verifyPackage(path, probeBudget); !errors.Is(err, timeout) {
		t.Fatalf("got %v", err)
	}
	probeLog(t, "--version\n--capabilities --json\n")
	emptyHome(t, home)
}

func TestInvalidArguments(t *testing.T) {
	home, _ := fixture(t)
	for _, args := range [][]string{{"check", "--json"}, {"install", "unsupported"}, {"uninstall"}} {
		if status := Run(args, "", nil); status != 2 {
			t.Fatalf("%v returned %d", args, status)
		}
	}
	if _, err := os.Stat(os.Getenv("WRK_TEST_LOG")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected probe log: %v", err)
	}
	emptyHome(t, home)
}

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--wrk-test-detached" {
		input, err := io.ReadAll(os.Stdin)
		if err != nil || len(input) != 0 || syscall.Getpgrp() != os.Getpid() {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestDetachedProbe(t *testing.T) {
	executable, err := os.Executable()
	must(t, err)
	_, err = probe(executable, []string{"--wrk-test-detached"}, time.Now().Add(probeBudget))
	must(t, err)
}

func TestStructuredOperationPreflight(t *testing.T) {
	for feature, operation := range map[string][]string{
		"workspace_verify": {"workspace", "verify", "--json"},
		"guarded_register": {"--register", "--repo", "/fixture", "--expect-common-dir", "/fixture/.git", "--expect-branch", "main", "--json"},
	} {
		for _, tc := range []struct {
			version, fields string
			allowed         bool
		}{
			{"2.6.0", `,"` + feature + `":1`, false},
			{"2.7.0", "", false},
			{"2.7.0", `,"` + feature + `":"1"`, false},
			{"2.7.0", `,"` + feature + `":2`, false},
			{"2.7.0", `,"` + feature + `":0,"` + feature + `":1`, false},
			{"2.7.0", `,"` + feature + `":1`, true},
		} {
			t.Run(feature+"/"+tc.version+tc.fields, func(t *testing.T) {
				home, binary := fixture(t)
				path, err := binary()
				must(t, err)
				t.Setenv("WRK_TEST_VERSION", tc.version)
				t.Setenv("WRK_TEST_FEATURES", tc.fields)
				err = verifyPackage(path, probeBudget, feature)
				if (err == nil) != tc.allowed {
					t.Fatalf("unexpected preflight result: %v", err)
				}
				want := "--version\n--capabilities --json\n"
				if err == nil {
					// The fixture logs and rejects every operation after the two probes.
					if _, err := probe(path, operation, time.Now().Add(probeBudget)); err == nil {
						t.Fatal("fixture accepted operation")
					}
					want += strings.Join(operation, " ") + "\n"
				}
				probeLog(t, want)
				emptyHome(t, home)
			})
		}
	}
}
