package interactive

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInspectionChecksCollisionsAndRevalidates(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "tmux.log")
	t.Setenv("INSPECT_LOG", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	scripts := map[string]string{
		"tmux": `[ "$1" = "list-sessions" ] && exit 0
printf '%s\n' "$*" >> "$INSPECT_LOG"
case "$1 $3" in
  "has-session =worker") exit 0 ;;
  "has-session "*) exit 1 ;;
esac
exit 99
`,
		"aoe": `[ "$*" = "list --json" ] || exit 99
printf '%s\n' '[{"id":"live","title":"live"},{"id":"trash","title":"checkout-trash"}]'
`,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	a := app{aoe: true, input: bufio.NewReader(strings.NewReader("worker\nlive\ntrash\nfresh\n"))}
	calls := 0
	err := a.inspect("/repo/checkout", func() bool {
		calls++
		return calls <= 4
	})
	if !errors.Is(err, errStale) {
		t.Fatalf("got %v, want stale error before session creation", err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "has-session -t =worker\nhas-session -t =live\nhas-session -t =trash\nhas-session -t =fresh\n"
	if string(data) != want {
		t.Fatalf("unexpected tmux calls: %q", data)
	}
}

func TestCreateInspectionSessionExactPath(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "wrk-inspect-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	socket := filepath.Join(root, "s")
	out, err := exec.Command("tmux", "-S", socket, "-f", "/dev/null", "new-session", "-ds", "worker").CombinedOutput()
	if err != nil && strings.Contains(string(out), "Operation not permitted") {
		t.Skipf("cannot create a tmux server in this sandbox: %s", out)
	}
	if err != nil {
		t.Fatalf("create worker: %v: %s", err, out)
	}
	defer exec.Command("tmux", "-S", socket, "kill-server").Run()
	t.Setenv("TMUX", socket+",0,0")
	worker := exec.Command("tmux", "-C", "attach-session", "-t", "=worker")
	input, err := worker.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		_ = worker.Wait()
	}()
	deadline := time.Now().Add(3 * time.Second)
	for output("tmux", "list-clients", "-t", "=worker", "-F", "#{client_session}") != "worker" {
		if time.Now().After(deadline) {
			t.Fatal("worker client did not attach")
		}
		time.Sleep(20 * time.Millisecond)
	}
	path := filepath.Join(root, "literal\tline\n#{session_name} 'quoted'")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := createInspectionSession(path, "fresh")
	if err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command("tmux", "display-message", "-p", "-t", id+":", "#{pane_current_path}").Output()
	if err != nil || string(got) != path+"\n" {
		t.Fatalf("shell path = %q, want %q: %v", got, path, err)
	}
	if got := output("tmux", "list-clients", "-t", "=worker", "-F", "#{client_session}"); got != "worker" {
		t.Fatalf("worker client attachment changed: %q", got)
	}
}

func TestAttachInspectionSessionTargetsOnlyFreshSession(t *testing.T) {
	bin := t.TempDir()
	log := filepath.Join(bin, "attach.log")
	t.Setenv("INSPECT_LOG", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$INSPECT_LOG\"\n"
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX", "")
	if err := attachInspectionSession("$12"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX", "/tmp/test,1,0")
	if err := attachInspectionSession("$13"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if want := "attach-session -t $12\nswitch-client -t $13\n"; string(got) != want {
		t.Fatalf("tmux commands = %q, want %q", got, want)
	}
}
