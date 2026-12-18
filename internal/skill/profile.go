package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

var profileVariables = map[string]string{
	"codex": "CODEX_HOME", "claude": "CLAUDE_CONFIG_DIR", "copilot": "COPILOT_HOME",
}

func effectiveProfile(host string) (string, error) {
	variable, ok := profileVariables[host]
	if !ok {
		return "", fmt.Errorf("unknown harness %q", host)
	}
	path, set := os.LookupEnv(variable)
	if !set {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, "."+host)
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return path, fmt.Errorf("expected a clean absolute profile path for %s", variable)
	}
	return systemPath(path), nil
}

func systemPath(path string) string {
	// macOS exposes these system-owned directories through fixed root aliases.
	if runtime.GOOS == "darwin" && (strings.HasPrefix(path, "/var/") || strings.HasPrefix(path, "/tmp/")) {
		alias := "/" + strings.Split(path, "/")[1]
		if target, err := os.Readlink(alias); err == nil && target == "private"+alias {
			path = "/private" + path
		}
	}
	return path
}

// Check every existing component before creating directories or opening a lock.
func safeDirectory(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("expected a clean absolute directory path at %q", path)
	}
	return validateDirectory(systemPath(path), true)
}

func validateDirectory(path string, leaf bool) error {
	if path != "/" {
		if err := validateDirectory(filepath.Dir(path), false); err != nil {
			return err
		}
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("unsafe directory %q", path)
	}
	stat := info.Sys().(*syscall.Stat_t)
	user := uint32(os.Geteuid())
	stickyParent := !leaf && stat.Uid == 0 && info.Mode()&os.ModeSticky != 0
	if (leaf && stat.Uid != user) || (stat.Uid != user && stat.Uid != 0) ||
		(info.Mode().Perm()&0o022 != 0 && !stickyParent) {
		return fmt.Errorf("unsafe directory ownership or permissions at %q", path)
	}
	return nil
}

func lockDirectory(path string) (func(), error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	return func() { _ = syscall.Close(fd) }, nil
}
