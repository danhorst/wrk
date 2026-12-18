package interactive

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

var errStale = errors.New("worktree selection is stale")

func (a *app) inspectionNameTaken(path, label, name string) (bool, error) {
	if quiet("tmux", "has-session", "-t", "="+name) == nil ||
		label != name && quiet("tmux", "has-session", "-t", "="+label) == nil {
		return true, nil
	}
	for _, session := range tmuxSessions(false) {
		if strings.HasPrefix(session.name, "wrk-") && strings.HasSuffix(session.name, "__"+name) {
			return true, nil
		}
	}
	if !a.aoe {
		return false, nil
	}
	// The JSON listing contains persisted sessions, including the trash.
	data, err := exec.Command("aoe", "list", "--json").Output()
	if err != nil {
		return false, fmt.Errorf("checking aoe session names: %w", err)
	}
	var sessions []aoeSession
	if err := json.Unmarshal(data, &sessions); err != nil {
		return false, fmt.Errorf("reading aoe session names: %w", err)
	}
	title := filepath.Base(path) + "-" + branchName(label)
	for _, session := range sessions {
		if session.Title == title || session.Title == label || session.Title == name {
			return true, nil
		}
	}
	return false, nil
}

func (a *app) inspect(path string, valid func() bool) error {
	for {
		if !valid() {
			return errStale
		}
		label := a.read("Session name: ", os.Stderr)
		if label == "" {
			return nil
		}
		name := sessionLabel(label)
		taken, err := a.inspectionNameTaken(path, label, name)
		if err != nil {
			return err
		}
		if taken {
			fmt.Fprintln(os.Stderr, "Session name already in use. Choose another name.")
			continue
		}
		if !valid() {
			return errStale
		}
		id, err := createInspectionSession(path, name)
		if err != nil {
			// new-session without -A atomically rejects a competing creation.
			if quiet("tmux", "has-session", "-t", "="+name) == nil {
				fmt.Fprintln(os.Stderr, "Session name already in use. Choose another name.")
				continue
			}
			if !valid() {
				return errStale
			}
			return err
		}
		return attachInspectionSession(id)
	}
}

func createInspectionSession(path, name string) (string, error) {
	cmd := exec.Command("tmux", "new-session", "-d", "-s", name, "-P", "-F", "#{session_id}")
	// tmux defaults to the client's cwd. Passing -c would expand tmux
	// formats embedded in the checkout path.
	cmd.Dir, cmd.Stderr = path, os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("creating inspection session: %w", err)
	}
	id := strings.TrimSpace(string(data))
	number, prefixed := strings.CutPrefix(id, "$")
	if _, err := strconv.ParseUint(number, 10, 64); !prefixed || err != nil {
		return "", fmt.Errorf("tmux returned an invalid inspection session ID %q", id)
	}
	return id, nil
}

func attachInspectionSession(id string) error {
	if os.Getenv("TMUX") != "" {
		return foreground(exec.Command("tmux", "switch-client", "-t", id))
	}
	return foreground(exec.Command("tmux", "attach-session", "-t", id))
}
