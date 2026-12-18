package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHarnessSkillLifecycle(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_VERSION", "2.7.0")
	t.Setenv("WRK_TEST_FEATURES", `,"workspace_verify":1,"guarded_register":1`)
	for host, variable := range profileVariables {
		t.Run(host, func(t *testing.T) {
			profile := filepath.Join(home, host+" profile")
			t.Setenv(variable, profile)
			operate := func(action, want string, harness bool) {
				t.Helper()
				gotProfile, status, err := manage(action, host, "", []byte("embedded"), binary, harness)
				must(t, err)
				if gotProfile != systemPath(profile) || status != want {
					t.Fatalf("%s: %q %s", action, gotProfile, status)
				}
			}
			operate("check", "missing", true)
			if _, err := os.Lstat(profile); !os.IsNotExist(err) {
				t.Fatalf("check wrote profile: %v", err)
			}
			operate("install", "installed", true)
			receiptPath := filepath.Join(profile, receiptDirectory, receiptEntry)
			receipt, err := os.ReadFile(receiptPath)
			must(t, err)
			operate("install", "installed", true)
			again, err := os.ReadFile(receiptPath)
			must(t, err)
			if string(again) != string(receipt) {
				t.Fatal("receipt changed on replay")
			}
			operate("uninstall", "missing", true)
			operate("uninstall", "missing", true)
			operate("install", "installed", false)
			operate("install", "installed", true)
			operate("uninstall", "installed", true)
			operate("uninstall", "missing", false)
			operate("install", "installed", true)
			operate("install", "installed", false)
			operate("uninstall", "installed", true)
			if _, err := os.Lstat(filepath.Join(home, "."+host)); !os.IsNotExist(err) {
				t.Fatalf("default profile changed: %v", err)
			}
		})
	}
}

func TestHarnessSkillInterruptedAndReplaced(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_VERSION", "2.7.0")
	t.Setenv("WRK_TEST_FEATURES", `,"workspace_verify":1,"guarded_register":1`)
	profile := filepath.Join(home, ".codex")
	operate := func(action string) (string, error) {
		_, status, err := manage(action, "codex", "", []byte("embedded"), binary, true)
		return status, err
	}
	_, err := operate("install")
	must(t, err)
	link := filepath.Join(profile, "skills", name)
	pending := filepath.Join(profile, receiptDirectory, stagedEntry)
	must(t, os.Rename(link, pending))
	status, err := operate("install")
	must(t, err)
	if status != "installed" {
		t.Fatalf("interruption recovery status %s", status)
	}
	target, err := os.Readlink(link)
	must(t, err)
	must(t, os.Rename(link, link+".old"))
	must(t, os.Symlink(target, link))
	if status, err := operate("uninstall"); err == nil || status != "changed" {
		t.Fatalf("replacement status %s, error %v", status, err)
	}
	for _, action := range []string{"install", "uninstall"} {
		if _, _, err := manage(action, "codex", "", []byte("embedded"), binary, false); err == nil {
			t.Fatalf("skill %s accepted replacement", action)
		}
	}
	if !ownedLink(link, target) {
		t.Fatal("same-target replacement was removed")
	}
	must(t, os.Rename(link, pending))
	for _, action := range []string{"install", "check", "uninstall"} {
		if _, err := operate(action); err == nil {
			t.Fatalf("%s accepted a replaced pending link", action)
		}
	}
	if !ownedLink(pending, target) {
		t.Fatal("pending replacement was moved or removed")
	}
}

func TestHarnessUnsafeProfileBeforeWrites(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_VERSION", "2.7.0")
	t.Setenv("WRK_TEST_FEATURES", `,"workspace_verify":1,"guarded_register":1`)
	symlink := filepath.Join(home, "profile")
	outside := t.TempDir()
	must(t, os.Symlink(outside, symlink))
	for _, profile := range []string{symlink, "relative", "", filepath.Join(home, ".local", "share", "wrk", "skills"), filepath.Join(home, ".LOCAL", "share", "wrk", "skills")} {
		t.Setenv("CODEX_HOME", profile)
		if _, _, err := manage("install", "codex", "", []byte("embedded"), binary, true); err == nil {
			t.Fatalf("accepted unsafe profile %q", profile)
		}
	}
	emptyHome(t, outside)
	if _, err := os.Lstat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatalf("unsafe path materialized shared skill: %v", err)
	}
}

func TestHarnessConcurrentInstallAndSkillUpgrade(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_VERSION", "2.7.0")
	t.Setenv("WRK_TEST_FEATURES", `,"workspace_verify":1,"guarded_register":1`)
	done := make(chan error, 4)
	for i := 0; i < cap(done); i++ {
		go func() {
			_, _, err := manage("install", "codex", "", []byte("old"), binary, true)
			done <- err
		}()
	}
	for i := 0; i < cap(done); i++ {
		must(t, <-done)
	}
	profile, status, err := manage("check", "codex", "", []byte("new"), binary, true)
	if status != "incompatible" || err == nil || profile != systemPath(filepath.Join(home, ".codex")) {
		t.Fatalf("upgrade check returned %q %s %v", profile, status, err)
	}
	_, status, err = manage("install", "codex", "", []byte("new"), binary, true)
	must(t, err)
	if status != "installed" {
		t.Fatalf("upgrade status %s", status)
	}
}

func TestHarnessPackagedSourceDrift(t *testing.T) {
	home, binary := fixture(t)
	t.Setenv("WRK_TEST_VERSION", "2.7.0")
	t.Setenv("WRK_TEST_FEATURES", `,"workspace_verify":1,"guarded_register":1`)
	root := t.TempDir()
	stable := filepath.Join(t.TempDir(), "opt")
	must(t, os.Symlink(root, stable))
	must(t, os.Mkdir(filepath.Join(root, name), 0o755))
	path := filepath.Join(root, name, "SKILL.md")
	operate := func(action string, ok bool) {
		t.Helper()
		_, status, err := manage(action, "codex", stable, []byte("current"), binary, true)
		if (err == nil) != ok || (!ok && status == "installed") {
			t.Fatalf("%s: %s, %v", action, status, err)
		}
	}
	operate("install", false)
	must(t, os.WriteFile(path, []byte("old"), 0o644))
	operate("install", false)
	emptyHome(t, home)
	must(t, os.WriteFile(path, []byte("current"), 0o644))
	operate("install", true)
	operate("check", true)
	must(t, os.Rename(path, path+".old"))
	must(t, os.Symlink(path+".old", path))
	operate("check", false)
	operate("install", false)
	must(t, os.Remove(path))
	operate("check", false)
	operate("uninstall", true)
	if _, err := os.Lstat(filepath.Join(home, ".codex", "skills", name)); !os.IsNotExist(err) {
		t.Fatalf("remaining link: %v", err)
	}
}

func TestHarnessDowngradeProbes(t *testing.T) {
	for version, probes := range map[string]string{
		"2.5.1": "--version\n",
		"2.6.0": "--version\n--capabilities --json\n",
	} {
		t.Run(version, func(t *testing.T) {
			home, binary := fixture(t)
			t.Setenv("WRK_TEST_VERSION", version)
			if _, _, err := manage("install", "claude", "", []byte("embedded"), binary, true); err == nil {
				t.Fatal("accepted downgraded binary")
			}
			probeLog(t, probes)
			emptyHome(t, home)
		})
	}
}
