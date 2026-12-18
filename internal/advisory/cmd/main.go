// Command cmd is a standalone candidate for offline hook protocol testing.
package main

import (
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danhorst/wrk/internal/advisory"
)

func main() {
	if len(os.Args) != 3 {
		return
	}
	flag, present := os.LookupEnv("WRK_ASSIGNED")
	if !present {
		return
	}

	// A process deadline also bounds blocked pipes. The standalone command
	// owns the process, so stalled I/O cannot keep a goroutine alive.
	deadline := time.AfterFunc(2*time.Second, func() { os.Exit(0) })
	defer deadline.Stop()
	// A host may stop reading either stream when a turn ends. A broken
	// pipe must not turn this optional reminder into a failed hook.
	signal.Ignore(syscall.SIGPIPE)
	stdout, stderr := advisory.Response(os.Args[1], os.Args[2], flag, present, os.Stdin)
	if stdout != "" {
		_, _ = io.WriteString(os.Stdout, stdout)
	}
	if stderr != "" {
		_, _ = io.WriteString(os.Stderr, stderr)
	}
}
