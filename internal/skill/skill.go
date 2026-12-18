// Package skill manages opt-in links to the packaged workspace skill.
package skill

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

const name = "wrk-workspaces"
const probeBudget = 5 * time.Second

var releaseVersion = regexp.MustCompile(`^wrk ([0-9]+)\.([0-9]+)\.([0-9]+)$`)
var timeout = errors.New("The wrk compatibility probe exceeded five seconds.")

func Run(args []string, skillRoot string, embedded []byte) int {
	if !slices.Equal(args, []string{"check"}) &&
		!(len(args) == 2 && (args[0] == "install" || args[0] == "uninstall") &&
			slices.Contains([]string{"codex", "claude", "copilot"}, args[1])) {
		fmt.Fprintln(os.Stderr, "Usage: wrk skill check | wrk skill {install|uninstall} {codex|claude|copilot}")
		return 2
	}
	if err := run(args, skillRoot, embedded, os.Executable); err != nil {
		fmt.Fprintln(os.Stderr, "wrk:", err)
		return 1
	}
	return 0
}

func run(args []string, skillRoot string, embedded []byte, executable func() (string, error)) error {
	action := args[0]
	if action != "uninstall" {
		path, err := executable()
		if err != nil {
			return err
		}
		if err := verifyPackage(path, probeBudget); err != nil {
			return err
		}
	}
	if action == "check" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	standalone := skillRoot == ""
	if standalone {
		skillRoot = filepath.Join(home, ".local", "share", "wrk", "skills")
	}
	target := filepath.Join(skillRoot, name)
	link := filepath.Join(home, "."+args[1], "skills", name)
	if action == "uninstall" {
		if !ownedLink(link, target) {
			return nil
		}
		if err := os.Remove(link); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		fmt.Printf("Removed wrk workspace skill link: %s\n", link)
		return nil
	}

	if standalone {
		if _, err := os.Lstat(link); err == nil && !ownedLink(link, target) {
			fmt.Fprintln(os.Stderr, "Preserving unrelated skill entry:", link)
			return nil
		}
		if err := materialize(target, embedded); err != nil {
			return err
		}
	}
	if info, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("The packaged skill is missing at %s.", target)
	}
	if ownedLink(link, target) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(target, link); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if !ownedLink(link, target) {
			fmt.Fprintln(os.Stderr, "Preserving unrelated skill entry:", link)
		}
		return nil
	}
	fmt.Printf("Linked wrk workspace skill: %s -> %s\n", link, target)
	return nil
}

func ownedLink(link, target string) bool {
	destination, err := os.Readlink(link)
	return err == nil && destination == target
}

func digest(data []byte) string {
	checksum := sha256.Sum256(data)
	return hex.EncodeToString(checksum[:])
}

func materialize(target string, embedded []byte) error {
	if len(embedded) == 0 {
		return fmt.Errorf("The packaged skill is missing at %s.", target)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(target, 0o755); err == nil {
		return writeSkill(target, embedded)
	} else if !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.IsDir() {
		marker, markerErr := readRegular(filepath.Join(target, ".wrk-owner"))
		current, currentErr := readRegular(filepath.Join(target, "SKILL.md"))
		if markerErr == nil && currentErr == nil && string(marker) == digest(current) {
			if bytes.Equal(current, embedded) {
				return nil
			}
			return writeSkill(target, embedded)
		}
	}
	return fmt.Errorf("Preserving unrelated skill entry: %s", target)
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file at %s", path)
	}
	return os.ReadFile(path)
}

func writeSkill(dir string, embedded []byte) error {
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"SKILL.md", embedded},
		{".wrk-owner", []byte(digest(embedded))},
	} {
		file, err := os.CreateTemp(dir, ".wrk-skill-*")
		if err != nil {
			return err
		}
		defer os.Remove(file.Name())
		_, writeErr := file.Write(entry.data)
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return err
		}
		if err := os.Rename(file.Name(), filepath.Join(dir, entry.name)); err != nil {
			return err
		}
	}
	return nil
}

func probe(executable string, flags []string, deadline time.Time) (string, error) {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return "", timeout
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer reader.Close()
	cmd := exec.Command(executable, flags...)
	cmd.Stdout = writer
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		writer.Close()
		return "", fmt.Errorf("wrk %s failed.", strings.Join(flags, " "))
	}
	writer.Close()
	type result struct {
		output []byte
		err    error
	}
	finished := make(chan result, 1)
	go func() {
		output, err := io.ReadAll(reader)
		finished <- result{output, errors.Join(err, cmd.Wait())}
	}()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case result := <-finished:
		if !time.Now().Before(deadline) {
			return "", timeout
		}
		if result.err != nil {
			return "", fmt.Errorf("wrk %s failed.", strings.Join(flags, " "))
		}
		return strings.TrimSpace(string(result.output)), nil
	case <-timer.C:
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		reader.Close()
		<-finished
		return "", timeout
	}
}

// The manual skill only needs 2.6. Structured callers must request each
// capability they intend to use, on the same pinned executable.
func verifyPackage(executable string, budget time.Duration, required ...string) error {
	if !filepath.IsAbs(executable) {
		return errors.New("A pinned absolute wrk executable is required.")
	}
	deadline := time.Now().Add(budget)
	version, err := probe(executable, []string{"--version"}, deadline)
	if err != nil {
		return err
	}
	match := releaseVersion.FindStringSubmatch(version)
	if match == nil || compareRelease(match[1:3], []string{"2", "6"}) < 0 {
		return errors.New("The wrk workspace skill requires a packaged release of wrk 2.6.0 or later.")
	}
	output, err := probe(executable, []string{"--capabilities", "--json"}, deadline)
	if err != nil {
		return err
	}
	if !json.Valid([]byte(output)) {
		return errors.New("wrk did not return valid capability JSON.")
	}
	// Decoding directly into a map would accept the last of two conflicting
	// capability versions. Reject ambiguous advertisements.
	decoder := json.NewDecoder(strings.NewReader(output))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return errors.New("wrk did not advertise workspace protocol 1.")
	}
	protocol := map[string]json.RawMessage{}
	for decoder.More() {
		key, err := decoder.Token()
		name, ok := key.(string)
		var raw json.RawMessage
		if err != nil || !ok || protocol[name] != nil || decoder.Decode(&raw) != nil {
			return errors.New("Invalid or duplicate wrk capability field.")
		}
		protocol[name] = raw
	}
	for key, value := range map[string]string{
		"schema_version": "1",
		"repository":     "null",
		"workspace":      "null",
		"error":          "null",
		"ok":             "true",
		"runtime_setup":  "false",
	} {
		if string(protocol[key]) != value {
			return errors.New("wrk did not advertise workspace protocol 1.")
		}
	}
	for _, key := range []string{"operation", "result"} {
		var value string
		if json.Unmarshal(protocol[key], &value) != nil || value != "capabilities" {
			return errors.New("wrk did not advertise workspace protocol 1.")
		}
	}
	var operations []json.RawMessage
	if json.Unmarshal(protocol["operations"], &operations) != nil {
		return errors.New("wrk did not advertise workspace protocol 1.")
	}
	var names []string
	for _, raw := range operations {
		var operation string
		if json.Unmarshal(raw, &operation) != nil || operation == "" {
			return errors.New("wrk did not advertise workspace protocol 1.")
		}
		names = append(names, operation)
	}
	for _, name := range []string{"ensure", "context", "register"} {
		if !slices.Contains(names, name) {
			return errors.New("wrk did not advertise workspace protocol 1.")
		}
	}
	for _, feature := range required {
		if compareRelease(match[1:3], []string{"2", "7"}) < 0 || string(protocol[feature]) != "1" {
			return fmt.Errorf("A packaged wrk 2.7.0 or later advertising %s version 1 is required.", feature)
		}
	}
	return nil
}

// Compare decimal version components without bounding their size.
func compareRelease(actual, minimum []string) int {
	for i, value := range actual {
		value = strings.TrimLeft(value, "0")
		if len(value) != len(minimum[i]) {
			return len(value) - len(minimum[i])
		}
		if result := strings.Compare(value, minimum[i]); result != 0 {
			return result
		}
	}
	return 0
}
