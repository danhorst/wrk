// Package harness reports only integrations that have cleared their host's
// delivery and rollback checks. A skill link alone cannot establish those.
package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/danhorst/wrk/internal/skill"
)

var surfaces = map[string][]string{
	"codex":   {"Codex Desktop", "Codex CLI"},
	"claude":  {"Claude Code CLI"},
	"copilot": {"GitHub Copilot CLI"},
}

// Run handles the reserved harness command group without entering the picker.
func Run(args []string, skillRoot string, embedded []byte) int {
	if len(args) != 2 || !slices.Contains([]string{"install", "check", "uninstall"}, args[0]) || surfaces[args[1]] == nil {
		fmt.Fprintln(os.Stderr, "Usage: wrk harness {install|check|uninstall} {codex|claude|copilot}")
		return 2
	}
	action, host := args[0], args[1]
	profile, status, err := skill.Harness(action, host, skillRoot, embedded)
	if status == "" {
		status = "unknown"
	}
	fmt.Printf("Profile: %q\nSkill: %s\n", profile, status)
	if action != "uninstall" {
		if err == nil {
			fmt.Println("Workspace protocol: verified (workspace_verify 1, guarded_register 1)")
		} else {
			fmt.Println("Workspace protocol: unconfirmed")
		}
	}
	// Do not run host binaries to infer support. Even a version query can
	// initialize a profile. No host version has passed the live gates yet.
	for _, surface := range surfaces[host] {
		fmt.Printf("%s: manual only (no verified adapter version)\n", surface)
	}
	fmt.Println("Hooks: not installed by wrk")
	fmt.Println("Trust: unknown (unchanged)")
	fmt.Println("Editor dispatch and assignment recovery: unverified")
	fmt.Println("Reminder delivery: unverified")
	fmt.Println("Stop diagnostic visibility: unverified")
	if host == "codex" {
		fmt.Println("Desktop worktree root: unknown (unchanged). Review Settings > Worktrees > Worktree root.")
	} else {
		fmt.Println("Worktree root: selected by the caller (unchanged)")
	}
	if action != "uninstall" {
		root := os.Getenv("WRK_WORKTREE_ROOT")
		if root == "" {
			if home, e := os.UserHomeDir(); e == nil {
				root = filepath.Join(home, ".wrk", "worktrees")
			}
		}
		if filepath.IsAbs(root) {
			fmt.Printf("Preferred wrk root: %q\n", root)
		} else {
			fmt.Println("Preferred wrk root: unknown. Choose an absolute WRK_WORKTREE_ROOT.")
		}
		fmt.Println("For assigned work, recover the handoff and run wrk workspace verify from the editor before editing or claiming tasks.")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "wrk:", err)
		return 1
	}
	if action != "uninstall" && status != "installed" {
		fmt.Fprintf(os.Stderr, "wrk: skill %s. Review the profile before running wrk harness install %s.\n", status, host)
		return 1
	}
	return 0
}
