# Go migration verification

Tested on macOS arm64 with Go 1.27.5, Git 2.56.1, Homebrew Beads 1.4.0 and Dolt 2.8.4. The local tap formula used a temporary 2.6.0 version and a disposable prefix. The checked-in tap still points to 2.5.1.

| Check | Result |
| --- | --- |
| Reference comparison | All 17 sampled commands matched c638711 on status, stderr and stdout, comparing JSON by value. Samples included help, list, kill, cleanup, capabilities, invalid options and context inside and outside a checkout. |
| Go | Tests passed with the race detector. Vet passed. Linux amd64 cross-build succeeded. |
| CLI and cleanup | 12 Bats tests passed. The picker tests stub fzf, tmux and aoe. Cleanup uses real Git and includes registration during confirmation. |
| Workspaces | Unchanged Ruby suite passed with 9 tests and 1,051 assertions, including concurrent preparation and interrupted children. |
| Beads | Unchanged Ruby suite passed against a disposable store, including routing refusal, competing claims, dependencies, evidence, guarded close, restart and native backup recovery. |
| Agent workflow | Four Sol workers verified identities in three attached checkouts. One resumed with its original actor across repositories. Two shared a checkout with distinct files. Independent and shared races each produced one winner. Lost responses, failed comments, stale close, restart and rollback were checked. The server was stopped and the synthetic worktrees retired. |
| Workstation | Two adapter unit tests passed. The packaged shortcut resolved the trial store. Repeated setup and rollback covered all three harness links in a disposable home. |

Run `make integration` from the repository root with Go, Bats, Git, Ruby 3.2+ with Minitest, Homebrew Beads and Dolt. Set `WRK_BIN` to an absolute executable path to exercise a package. Run `go test -race ./...` separately.

Live terminal attachment and Linux execution remain unverified. The [agent acceptance scenarios](../20261216-162003-wrk-agent-workspaces/acceptance.md) still have two host-dependent gaps in A4 and A7. This run did not force loss of Desktop attachment or context compaction and clearing. No release or bottle was published.
