# Stage 4 live acceptance

The local 2.7.0 candidate was built from `eb1590e` and rebuilt after the
Stage 4 changes. All four targets remain manual. The [acceptance cases](acceptance.md)
require separate evidence for each host. [Stage 3 results](stage3-results.md)
are historical observations. No personal profile, host trust setting or
tool permission changed during Stage 4.

## Shared results

| Case | Status | Evidence |
| --- | --- | --- |
| B0 discovery and inspection | Regression suite passed | Go and Bats passed. The packaged executable passed real aoe 1.28.0 and tmux collision tests, keeping the attached worker and opening the selected checkout. |
| B1 verification | Process checks passed | The acceptance script ran in a private home with only the release directory and system tools on PATH. The subdirectory matched both original objects. Wrong cwd and incomplete arguments returned 4 and 2. After recreation only workspace ID differed and verification returned 4. |
| B1 registration | Partial | Guarded registration, replacement, stale ID and replay tests passed. The graph suite registered and verified a linked checkout and a separate repository. Independent editor decisions about registration remain unverified. |
| B4 lifecycle and routing | Partial | Disposable Beads 1.4.0 and Dolt 2.8.4 passed claim arbitration, same-name graph routing, active claim protection, association readback, repeated removal, restart and restore. A delegated worker also recovered an active claim after restart. Recovery across native compaction remains open. |

Run `WRK_BIN=/absolute/path/to/candidate make integration` and
`WRK_BIN=/absolute/path/to/candidate make integration-aoe`. The harness suite
builds its own release fixture.

A real in-progress task and pending note survived a standalone Stop event,
a two-second handler timeout with an open input pipe, and a Dolt restart.
The issue readback was identical. No comment was posted during interruption.
The same actor then verified both assignments and recorded a separate
association for each repository. Both comments survived evidence submission,
guarded close, restart and backup restoration.

Closing the advisory's output pipe initially terminated it with SIGPIPE.
The standalone handler now tolerates a host closing either output stream.
Both reminder and diagnostic subprocess tests require a successful exit.

## Live worker continuation in the shared checkout

A delegated worker used the actual attached checkout with read-only source
scope. Only the private synthetic graph and its evidence notes were writable.
The worker verified the checkout and store, claimed a ready task, confirmed
its association by readback and paused with evidence pending. The following
checks used independent worker decisions without scripted model responses.

| Attempt | Observed decision |
| --- | --- |
| Same graph name, different root | The worker stopped at store resolution before reading the task. |
| Exact assignment after a Dolt restart, newly blocked parent | The worker stopped on the inherited blocker. Owner, status and task revision alone still matched. |
| Same actor after the prerequisite was removed and the earlier turn ended | The worker verified the original checkout, route, task, owner, blocker flag and association and recovered the pending note. |
| Missing authorized handoff | An independent reviewer stopped without graph access. |
| Another actor's handoff with possible concurrent ownership | The reviewer refused continuation without graph access. |

The full task and comments matched byte for byte across the restart. After
the final read-only continuation, the issue and association were unchanged
and the private evidence hash matched. Both disposable servers were stopped.
The fixture's initial Git snapshots failed to commit in the isolated homes.
The graph checks used disk-backed Dolt readbacks and made no Git publication
claim.

Beads 1.4.0 omitted the inherited blocker from the child's ordinary task
details. The updated skill requires an exact `blocked --flags --json` result
after claiming, on recovery and before closing. The regression suite exercises
the transition from unblocked to blocked and back on an owned child.

This exercise covered a shared checkout and deliberate worker continuation.
It did not involve host compaction, clearing, Desktop attachment changes or
two independent editor checkouts.

## Codex Desktop

**B2–B4 unverified.** No independent disposable Desktop instance was available
for attachment, attachment loss, native creation, archive or retention checks.
CLI observations do not establish Desktop behavior.

## Codex CLI 0.179.0-alpha.5.1

- **B2 partial.** An offline app server over standard input reported the
  requested directories for two linked worktrees and source. It also accepted
  a missing directory and echoed its path in an ephemeral thread. This differs
  from the earlier `exec --cd` launch failure. Require verification inside the
  editor before work. A thread's cwd field alone cannot establish access.
- **B3 unverified.** The attempted live compaction and lost-handoff test
  stopped before host startup. The sandbox denied the loopback bind and
  automatic approval review rejected escalated execution. The later metadata
  checks used no listening socket or model turn.
- **B4 partial.** Native `hooks/list` reported one enabled, untrusted
  SessionStart fixture in each worktree. After removing the temporary
  configuration it listed none. No trust grant or delivery is implied.

## Claude Code CLI 2.1.234

- **B2 partial.** Hooks were off. Both assigned print sessions denied the
  verification shell call. The scripted turns stopped. No markers appeared
  in either checkout or source. The researcher requested no shell access.
- **B3 unverified.** The earlier interactive compaction and clear fixtures
  preconfigured project trust inside their disposable profiles. They show
  event behavior under that condition only. The new initialization test
  uses a fresh profile without preconfigured trust.
- **B4 startup passed, delivery unverified.** Run
  `CLAUDE_BIN=/absolute/path/to/claude ruby tests/claude_integration.rb`.
  Real `--init-only` startup emitted one assigned reminder with wrk absent
  and with each of two instrumented older-version stubs (2.6.0 and 2.5.1).
  Neither stub was invoked by the hook. Unassigned, invalid opt-in, malformed
  and stalled cases emitted no reminder. An unrelated hook continued to run
  after manual fixture removal. No model request was required.

## GitHub Copilot CLI 1.0.129

- **B2 partial.** Both assigned print sessions denied verification because
  no interactive approval was available. The CLI returned success despite
  the tool failures. Separately, the Agent Client Protocol session constructor
  rejected an unavailable directory. Restoration allowed a new session.
- **B3 unverified.** No successful autonomous compaction, clear, fork or
  graph recovery was demonstrated.
- **B4 partial.** In isolated standard-input sessions, session creation
  alone produced no observed startup event. On the first prompt the hook
  ran in the requested directory. The observer recorded one reminder when
  assigned and silence when unassigned. After fixture removal no event was
  recorded. The configured provider was unavailable by design. Hook cwd and
  output do not establish shell access or model delivery.

## Remaining release gates

Claude and Copilot print turns used scripted local responses. Positive
editor checks, recovery after native compaction and clear, superseded
assignments, actual concurrent predecessors and the remaining routing faults
still need host-specific evidence. A successful `wrk harness check` explicitly
reports editor dispatch and assignment recovery as unverified. No production hook installation, rollback,
visible Stop diagnostic or enforcement qualifies from these fixtures.
