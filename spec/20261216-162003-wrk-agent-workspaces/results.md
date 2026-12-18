# Bash and Ruby reference results, 2026-12-17

For the Go port, see [migration results](../20261217-163356-wrk-go-migration/results.md).

The implementation is ready for review. Full rollout is pending live harness verification.
These results cover the [acceptance scenarios](acceptance.md) on macOS with Git 2.56.1, Homebrew Ruby 4.0.10, Homebrew Beads 1.4.0 and Dolt 2.8.4.
The candidate used the tap formula's install method through Homebrew Ruby with a disposable prefix and a local 2.6.0 version substitution.
The initial run exposed a Unicode branch comparison error under a minimal environment.
After the UTF-8 correction, the rebuilt package passed the full workspace and graph suites.
All live graph calls used `wrk beads` without a dotfiles directory on PATH.
Workstation adoption and its forwarding shortcut were tested separately.
No tagged release, bottle, production store or application checkout was used.

| Scenario | Result     | Evidence |
| -------- | ---------- | -------- |
| A1       | Pass       | Candidate advertised schema 1. The standalone installer linked one source into each of three harnesses in an isolated home, including repeat installation and simulated keg replacement. Version, deadline, unrelated entry and rollback tests passed. |
| A2       | Pass       | Real checkout creation, dirty reuse, move, recreation, registration, broken pointers and corrupt metadata passed. |
| A3       | Pass       | Two independent processes converged on a single identity. Foreign, unmanaged, occupied and aliased targets were refused. |
| A4       | Unverified | Two Codex editors used Desktop-attached worktrees and distinct actors. Marker contents and isolation passed. A read-only researcher created no resources. A fresh child stopped with a parent-only handoff and incorrect directory. Actual loss of the attachment facility was not induced. |
| A5       | Pass       | Two real claim processes yielded one winner. An open parent allowed its child. An external blocker on the parent hid the child. Optional runtime dependencies stayed off the core path. Mermaid showed both edge types. |
| A6       | Pass       | One resumed editor recorded both repository and workspace associations on one task. Two additional editors shared one checkout with disjoint marker files and one integration owner. A separate same-checkout claim race yielded one winner. |
| A7       | Unverified | A paused worker resumed from its exact private handoff, verified ownership and continued with the same actor. Fresh workers had different actors. Store and routing tests passed. Forced context compaction and ambiguous context clearing were not available through the harness controls used here. |
| A8       | Pass       | Discarded claim and close responses were resolved by reading the task. A failed file comment left the claim open. Verified evidence preceded close. Reassignment caused the stale close to exit 13. |
| A9       | Pass       | A disposable server restart preserved active ownership, closed tasks, comments, dependencies and readiness. Independent wrk reads returned the original IDs. |
| A10      | Pass       | A surviving child excluded a competitor for the ten-second wait. Both interruption points recovered by inspection and registration. Cleanup protected managed, dirty, locked, newly registered and prunable targets. |
| A11      | Pass       | Removing the owned skill links twice preserved markers, IDs and task evidence. The retained actor continued an open task and confirmed completion. The wrk guide documents coordinated transfer. Workstation setup and rollback also passed twice. |

## Repeating the checks

Run the following from the wrk checkout with a disposable candidate prefix.
The Ruby suites use the installed executable. Bats also stages an isolated package to exercise upgrade and compatibility behavior.

```sh
export WRK_BIN=/absolute/candidate/prefix/bin/wrk
bats tests
ruby tests/workspaces_test.rb
ruby tests/beads_integration.rb
```

All 36 Bats cases and nine Minitest cases passed.
The separate Beads integration suite passed with real loopback server access, including backup and restore.
In work-dotfiles, `python3 -B -m unittest discover -s agents/shared -p 'test_*.py' -v` passed both existing team setup and wrk delegation checks.
The wrk distribution and its new test suites require no Python interpreter.

The live dispatch, continuation, negative handoffs and rollback also require the separate harness steps in the acceptance plan.
Keep raw handoffs, task IDs, logs and synthetic graph data private.
