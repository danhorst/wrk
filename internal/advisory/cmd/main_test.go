package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("WRK_ADVISORY_TEST_PROCESS") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func TestStandaloneDeadline(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name              string
		assigned, stalled bool
	}{
		{"unassigned", false, true}, {"stalled", true, true}, {"resume", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, executable, "claude", "SessionStart")
			cmd.Env = []string{"WRK_ADVISORY_TEST_PROCESS=1", "PATH="}
			if tc.assigned {
				cmd.Env = append(cmd.Env, "WRK_ASSIGNED=1")
			}
			if tc.stalled {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer r.Close()
				defer w.Close()
				cmd.Stdin = r
			} else {
				cmd.Stdin = strings.NewReader(`{"hook_event_name":"SessionStart","source":"resume","transcript_path":"CANARY"}`)
			}
			start := time.Now()
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("advisory failed: %v", err)
			}
			if tc.stalled {
				if len(output) != 0 {
					t.Fatal("unexpected advisory output")
				}
				if !tc.assigned && time.Since(start) >= 2*time.Second {
					t.Fatal("unassigned handler waited for input")
				}
			} else if !bytes.Contains(output, []byte("additionalContext")) || bytes.Contains(output, []byte("CANARY")) {
				t.Fatal("unexpected reminder")
			}
		})
	}
}

func TestClosedHostStreams(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"1", "invalid"} {
		t.Run(flag, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Close()
			if err := reader.Close(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(executable, "claude", "SessionStart")
			cmd.Env = []string{"WRK_ADVISORY_TEST_PROCESS=1", "WRK_ASSIGNED=" + flag, "PATH="}
			cmd.Stdin = strings.NewReader(`{"hook_event_name":"SessionStart","source":"startup"}`)
			cmd.Stdout, cmd.Stderr = writer, writer
			if err := cmd.Run(); err != nil {
				t.Fatalf("closed host stream failed the hook: %v", err)
			}
		})
	}
}
