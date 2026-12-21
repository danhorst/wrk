# wrk 2.7 worktree discovery and workspace verification

Specification · 2026-12-17 · See [Stage 4 results](stage4-results.md) for the verified scope and remaining host checks.

Baseline is [PR #1](https://github.com/danhorst/wrk/pull/1), the [Go migration](../20261217-163356-wrk-go-migration/spec.md) at v2.6.0 (`3af1775`). Keep the [workspace contract](../20261216-162003-wrk-agent-workspaces/contracts.md) and [portable skill](../../skills/wrk-workspaces/SKILL.md). Both the [first results](../20261216-162003-wrk-agent-workspaces/results.md) and [migration results](../20261217-163356-wrk-go-migration/results.md) leave attachment loss and context recovery unverified.

## Settled workflow

A user can find an agent's checkout and inspect it without asking the agent for its path, interrupting it or attaching to its terminal. Independent agents use independent sessions by default. Managed sessions are optional. Never create a placeholder session to represent a Desktop chat. Sharing or takeover requires an explicit decision.

1. Extend `wrk --list` and the interactive picker to include Git worktrees of known projects. Query `git worktree list --porcelain -z` once per distinct common Git directory. Combine with existing discovery, deduplicate by physical checkout, preserve distinct worktrees, and show repository, branch or detached state and full path even with no session. Mark unavailable paths and per-repository failures without pruning or hiding other results. Git cannot identify a live agent. For each picker invocation map temporary numeric row IDs to exact checkout paths in memory. Escape control characters in display text and never parse it to recover paths. Resolve preview and selection by ID. Reject stale or unknown selections and refresh if the checkout moved or changed identity.
2. Extend the existing Ctrl-T named-session action to discovered worktree rows. Revalidate the exact checkout before opening a fresh shell there. On a session-name collision, ask for another name. Never reuse, restore or detach another session or change trust settings through this action. Keep ordinary project and vault behavior unchanged. Never redirect to source, switch branches, copy .env, run project setup, register, attach to the worker or change cleanup eligibility through discovery or inspection. No skill, hooks, IDs, task system or session backend required to list worktrees.
3. The skill and opted-in reminders direct agents to discover existing work and prefer `wrk --ensure` for new worktrees under `WRK_WORKTREE_ROOT` (default `~/.wrk/worktrees/`) using UUID/REPO. Prefer the same root for native creation where possible. A harness that needs its own creation flow or root can use it. A hook may run too late to choose the destination. Always discover Git-linked checkouts, including ones outside that root.
4. An assignment adds explicit scope and safety checks. Discovery alone never authorizes editing. For a native checkout without wrk IDs, inspection works immediately. An explicitly assigned agent may register its native checkout before editing. Task ownership only applies to explicitly adopted Beads work.

## Required behavior

- Ordinary unassigned use is silent and unchanged. Read-only research needs no worktree. An editor told to expect an assignment must stop before edits or task writes if the assignment is missing, stale, inconsistent or unverifiable. Loss of context does not cancel an assignment. If all context disappears, the software cannot distinguish that loss from ordinary use. Require a fresh coordinator decision before restarting assigned work.
- The coordinator creates a fresh literal `agent-UUIDv4` per independent worker, including children with inherited history. One actor follows that worker across repositories and its own helper processes. Never derive identity from branch, environment, parent, session, model, current assignee, cwd or hook input. A handoff records an explicit decision. It cannot authenticate the caller.
- The harness and coordinator own assignment storage and recovery. Keep the actor, scope and expected checkout details per repository in durable private context outside disposable checkouts. Restore the exact current instructions on continuation. Never search for a recent note. On fork or intentional fresh start issue a new actor and assignments. After ambiguous clear, lost instructions or possible overlap, pause for the coordinator. Continue with the retained actor only by deliberate decision after confirming no independent predecessor remains active.
- The harness owns dispatch, allowed roots and attachment. Require Desktop attachment checks only for Codex Desktop. For CLI workers verify launch and continued access in the assigned directory. The default Codex root is configurable. Verify attachment and actual editor cwd before claiming or editing, after resume or compaction, on each switch and whenever either may have changed. A shell pointed at the expected directory proves nothing about the editor. If the host cannot establish this correspondence, stop. Never fall back to source.
- Require a managed checkout with matching physical root, exact attached branch, repository ID and workspace ID together. A dirty tree neither grants nor revokes permission. Check intended edit targets against scope and root separately. A successful check is a snapshot. Recheck after external changes.
- Keep Beads and aoe optional and independent. No automatic claim, transfer, release, close, repair, cleanup or session management. Keep personal policy, deployment choices and graph names in work-dotfiles. Ship one text skill, usable without private configuration or adapters. Keep implementation in Go with Go and Ruby process tests.

## Agent-initiated registration

For a new explicit assignment to a native checkout without a workspace ID, the agent may register it directly using the guarded form below. First confirm the editor attachment, physical root, exact branch and membership in the assigned repository using its Git common directory and any existing repository ID. Require agreement with independently supplied instructions. Stop on ambiguity or conflict.

```sh
wrk --register --repo "$assigned_root" --expect-common-dir "$common_dir" --expect-branch "$branch" --json
```

If the repository already has an ID, also pass `--expect-repository-id RID`. Require both common directory and branch whenever guards are used. Use the physical root and common directory retained during preflight. Under the repository lock revalidate the checkout and compare the root, common directory, exact branch and any expected ID before returning existing IDs or assigning new ones. Reject incomplete guards as usage errors and mismatches as conflicts without writing identity. External Git operations do not share this lock. Recheck returned details against independent expectations before accepting them. Preserve unguarded 2.6 manual registration. Require advertised `guarded_register: 1` for agent registration and never retry without guards.

Retain the returned IDs with the harness and coordinator, then run verification from the editor before claiming or editing. A previously assigned ID that disappears or changes requires coordinator review. Never register a replacement to make a stale assignment pass. Discovery, inspection, hooks and verification never register anything. Registration preserves files, branch, Git worktree registration and task ownership.

## Interface

The harness selects the intended workspace before checking cwd, even if another assigned workspace would match. Use the physical path, exact branch and both IDs retained from preparation or deliberate registration. Never fill expected values from the live checkout being checked. Distinct actors sharing a checkout require explicit disjoint scopes and one integration owner. The coordinator checks these conditions. No wrk handoff files, recovery commands or assignment registry.

### Stateless workspace verification

Run the following command from the actual editor working directory. It compares all four required fields in one operation.

```sh
wrk workspace verify --path PATH --branch BRANCH --repository-id RID --workspace-id WID --json
```

The path is an expectation only. Never accept a cwd override or `--repo`. Actor and task checks stay outside this command.

Use the 2.6 context reader with inherited Git routing cleared. A physical subdirectory is valid. Stop assigned work outside Git, in a foreign nested root, unmanaged, detached or unborn checkout, on inconsistent registration or metadata, or on any mismatch. Never scan status, refresh the index, write locks, invoke graph tools, consult aoe or start services.

Verification uses the [schema 1 envelope](../20261216-162003-wrk-agent-workspaces/contracts.md#small-json-surface), operation `workspace.verify`, success `matched` with actual context, and stable differing field names on mismatch. Exit 2 for grammar, 3 for invalid expectations, 4 for conflict and 1 for Git or I/O failures. Keep existing context semantics unchanged.

### Harness integration

Use `wrk harness install HARNESS`, `wrk harness check HARNESS` and `wrk harness uninstall HARNESS` for the [combined integration](hooks.md). Defer doctor. Reserve new command groups before interactive dispatch and document picker name collisions.

Preserve 2.6 operations, metadata, interactive behavior outside reserved names and existing skill links. Document the [profile selection change](hooks.md#profile-selection-in-27) in the upgrade notes and command help for both interfaces. Extend capabilities additively with `workspace_verify: 1`, `guarded_register: 1` and supported hook adapter versions by harness. Pin one absolute executable. Run `--version` first, then only for a packaged 2.6+ release run `--capabilities --json` with null stdin, no controlling terminal and a shared five-second deadline. Require the 2.6 schema 1 success envelope, existing operations and runtime_setup false. For each new operation require packaged 2.7+ and its corresponding advertised capability at a supported version. A successful `skill check` alone is insufficient. Reject absent, malformed or unsupported required fields before invoking the operation. A 2.6 user can still follow the explicit manual skill. A requested structured check cannot silently downgrade. Missing, incompatible or timed-out verification stops assigned work.

### Graph gate

Without explicit adoption skip every graph step, regardless of installed tools, environment or checkout contents. Never install generic bd setup or prime hooks. For opted-in work confirm the exact coordinator-supplied absolute root, graph name, canonical store, actor and active full IDs against the current harness instructions. Set BEADS_WORKSPACES explicitly on every invocation. Before graph access run

```sh
BEADS_WORKSPACES="$root" wrk beads "$graph" --actor "$actor" --resolve-store
BEADS_WORKSPACES="$root" wrk beads "$graph" --actor "$actor" show "$task" --json
```

Run the second command only after successful exact store comparison, once per active ID. Require exact ID, assignee equal to the explicit actor, in_progress and no new blocker. Stop on uncertainty. For new work follow the [skill's explicit ready, claim and readback sequence](../../skills/wrk-workspaces/SKILL.md), then retain confirmed task IDs in harness context before editing. Preserve association comments on each repository, confirmed evidence, revision-guarded close and lost-response readback. A pending claim or failed comment stays open. No hook or verifier performs these operations.

## Progressive enforcement

Start with advisory hooks. Assigned workers must still stop on missing or failed verification. Evaluate pre-edit guards separately on each harness and version against the [guard criteria](hooks.md#guard-decision-gate). A validated guard requires separate explicit opt-in. Installing an integration never enables blocking by default.

## Independent harness releases

Evaluate Codex Desktop, Codex CLI, Claude Code CLI and GitHub Copilot CLI independently under the [release criteria](acceptance.md#release-criteria-by-target). No cross-harness parity gate. Keep the portable skill available throughout. Report verified capabilities, manual steps and unverified behavior per installed harness version in `wrk harness check`. Record reminder delivery and stop diagnostic visibility separately. Keep A4 and A7 as gates for each advertised workflow.

Review and implementation are separate. This draft authorizes no configuration changes, rollout or publication.
