# Stage 3 verification

Keep all four targets manual. No adapter version qualifies for activation.
The runs used disposable profiles and synthetic assignments. They left personal
profiles and trust settings unchanged. The CLI processes were real. Scripted
loopback model responses selected actions, so these observations establish host
behavior only. They cannot demonstrate independent worker decisions.

## Shared checks

- `make integration` passed Go tests and vet, 13 Bats cases, 16 workspace cases
  (1,910 assertions), 7 harness cases (195 assertions) and isolated Beads 1.4.0
  with Dolt 2.8.4. A live in-progress issue remained identical after install,
  check and two removals for each profile. The graph suite also checked claim
  arbitration, evidence, restart and restore.
- `make integration-aoe` passed with aoe 1.28.0, including tmux, live and
  trashed session collisions and preservation of the attached client.
- Profile tests cover custom paths with spaces, read-only status, replay,
  independent links, unrelated settings, invalid overrides and receipt drift.
  Go regressions cover replaced pending and published links, stale or missing
  package contents, and removal after package loss. A simulated 2.5.1 received
  only the version probe. A simulated 2.6.0 also received the capabilities
  probe. Neither installation wrote to the profile.
- Candidate advisory tests cover malformed payloads, stalled input, inactive
  invocations and omission of input canaries. The handler limits input to
  1 MiB and exits within a two-second budget. Live Claude and Copilot tests
  used separate temporary hook fixtures. The operator removed the fixtures
  explicitly. The product managed only skill links.

## Codex CLI 0.179.0-alpha.5.1

With hooks off, `exec --cd` ran shell checks of the physical cwd, assigned
actor and exact verification tuple. The default sandbox denied all three
initial writes. With `--sandbox workspace-write`, the fixture permitted
distinct markers only after matching verification. The expanded run used
sequential invocations and these final locations.

| Checkout | Markers |
| --- | --- |
| Both source directories | None |
| alpha | first, shared (second actor), restored-resume |
| beta | second |
| gamma in the other repository | other-repo (same actor as first) |

A research turn ran a read-only status check. Starting in source failed
verification with exit 4. Missing launch and same-thread resume with a moved
checkout both exited 1 before a model request. Restoration allowed verification
and the resume marker. Recreating the same branch at the same path and
registering it again rejected the prior assignment with exit 4 on workspace ID.

An isolated app-server thread completed `thread/compact/start` and persisted
a compacted record. The first scripted tool action on the next turn verified
the original assignment. An untrusted profile produced no hook invocation.
Trusted delivery, clear, stop visibility and live graph recovery remain open.

## Claude Code CLI 2.1.234

The launcher's working-directory change failed before process start for both
missing launch and moved resume. After restoration, the same session resumed.
The hook process cwd and event cwd matched the requested directory. Editor
marker isolation remains unverified.

- Simultaneous assigned and unassigned sessions received one and zero
  reminders respectively. Assigned resume emitted a recovery reminder.
  Unassigned resume ran a silent hook while the earlier reminder persisted
  in history. A fork received a fresh-decision notice alongside prior history.
- With hooks off and again with the fixture enabled, interactive `/compact`
  produced a summary request and native completion, followed by `/clear`.
  With hooks on, the first main request after compaction contained one recovery
  reminder. After clear it contained one fresh-decision notice and no previous
  recovery text. With hooks off all counts were zero.
- Native Stop ran silently. A separate exit-zero Stop diagnostic was invisible
  in default print output. Invalid opt-in also produced no visible diagnostic.
  A fresh assigned run after fixture removal and repeated harness uninstall
  received no reminder.

## GitHub Copilot CLI 1.0.129

A temporary macOS arm64 installation ran with a custom profile. Missing
`-C` launch and moved-directory `--resume` exited 1 before model requests.
Restoring the directory allowed the same session to resume.

- With per-process `WRK_ASSIGNED=1`, a new session received one notice
  covering possible clear and assigned resume received one recovery reminder.
  Unassigned startup and resume received zero. Concurrent assigned and
  unassigned requests in the same profile received one and zero respectively.
- Each normal turn triggered agentStop once without a forced turn. A synthetic
  exit-zero stop diagnostic and an invalid opt-in diagnostic were invisible
  in default print output. After fixture removal and repeated harness uninstall,
  an assigned reload triggered no hook and received no notice.
- Editor markers, compaction, clear, fork and graph recovery remain unverified.

## Release decision

No isolated Codex Desktop instance was available to test attachment loss,
native worktree roots, archiving or retention. CLI evidence does not cover
Desktop. B2 and B3 still require autonomous recovery and refusal, including
missing or superseded instructions, concurrent predecessors and live graph
ownership checks. B4 manual lifecycle checks passed. Full routing fault
coverage, production hook installation and rollback, visible stop diagnostics
and enforcement remain unverified. The empty adapter map and manual-only
`wrk harness check` output reflect those limits.
