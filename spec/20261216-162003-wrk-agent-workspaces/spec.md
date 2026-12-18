# wrk Agent Workspaces: First Release

Status: Local candidate implemented. [Acceptance results](results.md) record the remaining live harness checks.
This file, [contracts.md](contracts.md), and [acceptance.md](acceptance.md) define this release.

## Outcome

A coordinator gives each independent editing agent an assigned Git worktree and a distinct session actor.
That agent explicitly selects the shared Beads graph, claims ready work, records evidence, and continues with the same actor across its assigned repositories and deliberate session resumption.
Ambiguous identity or assignment stops work for deliberate handoff.

A user with the wrk distribution can run the entire workflow without a private dotfiles checkout.
Git preparation, context, registration, cleanup and skill management work without Beads, Dolt or a running harness.
Only `wrk beads` selects a graph and invokes the optional Beads tools.
The [acceptance scenarios](acceptance.md) exercise the installed package in an isolated home before checking workstation adoption separately.

## Release Boundary

| Included                                                                      | Owner                         |
| ----------------------------------------------------------------------------- | ----------------------------- |
| Git workspace commands, local identity, locking and safe legacy cleanup       | wrk                           |
| Named graph selection, actor checks, routing isolation and Mermaid output     | wrk beads                     |
| Portable workflow, compatibility check, skill links and safe removal          | wrk skill                     |
| User guide, executable tests and real Beads integration suite                 | wrk                           |
| Go executable, guide and packaged skill    | wrk and danhorst/homebrew-tap |
| Package selection, chosen harnesses, local graph policy and optional shortcut | Workstation dotfiles          |
| Assignment, actor creation, durable handoff and worker dispatch               | Coordinator and harness       |

The [interface contract](contracts.md) fixes the small caller-visible behavior needed to implement this release.
Internal helpers and tests belong with the implementation; there is no separate executable protocol model in this spec.

## Required Workflow

### Assign Before Editing

An independent editor gets its own worktree and branch.
The coordinator chooses an absolute destination and records the repository, branch, destination, and responsibility before launching the worker.
Successful preparation, a matching branch, or a clean tree does not confer editing permission.
Reuse requires an explicit continuation assignment or coordinated sharing, including when the tree is dirty.

An explicitly shared worktree needs nonoverlapping responsibilities and one integration owner; each worker still has a different actor.
Read-only repository research needs no new worktree or actor.
A researcher that uses Beads still receives an explicit actor for those graph commands.
The harness launches or directs agents; wrk never becomes an agent launcher.
Before claiming work or editing, the worker runs `wrk --context --json` from the actual editing directory without a repository override.
Compare the canonical root, repository ID, workspace ID and exact branch with the assignment. Require a managed match and verify the selected store as described in [the contract](contracts.md#beads-and-session-handoff).
Repeat these checks on resumption and each repository switch. A matching path alone cannot distinguish a replacement checkout.

### Carry One Explicit Actor

Before an agent edits or uses Beads, the coordinator or standalone worker generates one fresh actor of the form agent-UUIDv4 for that logical session.
Pass that literal actor in launch context and every Beads command; do not derive it from workspace, branch, pane, model, or inherited environment.
Tool subprocesses acting for that worker use its actor; an independently dispatched child gets a fresh actor even if it inherits conversation history or shares a worktree.
Native harness IDs can be recorded as labels, but do not determine ownership in this release.
Manual operator actor names remain supported when supplied explicitly.

Retain a small private handoff note through the harness's durable context facility or an explicitly named file outside disposable worktrees.
Record the actor, graph name, absolute workspace root for Beads, canonical store path, and each assignment’s responsibility, branch, canonical worktree path, repository ID and workspace ID. Update the note with full task IDs and evidence/retry details as work proceeds.
This is human-readable continuation context, not an ownership registry or another source of task status.
Keep it out of tracked dotfiles and application files; pass its exact location rather than searching for the newest note.

A deliberate continuation reads that context, retains the actor, and verifies each active claim in Beads before resuming edits.
A fresh session, fork, or a clear chosen as a new session gets a new actor.
If identity, store selection, assignment, or whether the previous worker is still active is unclear, stop before edits or task mutations and resolve the handoff explicitly.
Do not automatically rebind, infer an actor from task ownership, release claims, or transfer them because a process ended.

### Claim and Record Work

Use one explicitly named integration graph across repositories; workspace identity and graph selection remain independent.
Choose ready work and claim it before starting.
Claim ownership comes from Beads, not the earlier ready listing or a successful workspace preparation.
The same actor can repeat a claim, so distinct actors are necessary for independent workers.

After confirming ownership and before editing, add and verify a readable comment identifying the actor, relevant repository/workspace IDs and paths, and intended work.
When crossing repositories, retain earlier associations and add the new workspace context.
Before close, record durable implementation/test evidence and confirm it in the selected task's comments.
OpenSpec/the reviewed spec retains requirements and acceptance; Beads owns explicitly adopted execution claims, dependencies, status, and evidence.
Jira retains organizational commitments and linked issues.
When execution tracking is explicitly adopted, replace competing OpenSpec execution-completion checkboxes with Beads links; do not maintain both statuses.
Installing this workflow does not adopt a plan, import Hero tasks, or publish/synchronize graph data.

## Failure Policy

Preserve files, branches, metadata, claims, and prior evidence on failure.
An uncertain claim, comment or close requires explicit readback from the same graph before retry or further work.
A successful claim followed by failed evidence recording remains owned with evidence pending; do not close it.
An interrupted Git preparation requires inspection and ordinary Git repair/registration as described in the contract.
There is no automatic checkout replay, cleanup, claim expiry, actor recovery, or task transfer.

## Installation and Supported Path

Build the [Go executable](../20261217-163356-wrk-go-migration/spec.md) with Homebrew and use its stable opt path for the skill.
The CLI preserves the v2.5.1 Git branch behavior, including slashes, separately from sanitized directory and session labels.
Only users adopting graph tracking need Beads and Dolt. Neither is a package dependency.
The reference pair is Beads 1.4.0 and Dolt 2.8.4.
Use the [Beads guide](../../docs/beads.md) for setup, dependency semantics and recovery.

The formula installs the skill under `libexec/skills/wrk-workspaces` and leaves user configuration alone.
Operators select each harness explicitly with `wrk skill install` and can remove its link with `wrk skill uninstall`.
Workstation setup may call these commands and keep a `beads` shortcut that forwards arguments unchanged.
All graph behavior and link ownership checks stay in wrk.
Keep local graph names, application policies and workstation instruction sources in dotfiles.
The reference live acceptance path is Codex on this workstation.
Claude/Copilot can consume the same explicit handoff workflow; advertise a harness as verified only after its dispatch/continuation scenarios actually pass.
No lifecycle hook or harness-specific identity adapter is required for this release.
The skill is guidance and explicit actors are operational context; this release does not authenticate agents or prevent deliberate direct Git/bd use outside the workflow.

## Deferred

- Automatic rebind, native-ID migration, actor/candidate token codecs, binding lineages, supersession pointers, and parent-observation machinery.
- Hook-based context injection, compaction recovery, identity discovery, or resource/task mutation.
- A general recovery journal, automatic interrupted-checkout replay, and a preparation-abandonment API.
- Versioned task-provenance comments, automatic comment staging/deduplication, and evidence-manifest protocols.
- A scheduler, ownership service, automatic cleanup, runtime environment/port/trust setup, or remote task synchronization.
- Hero/Vita implementation, Jira changes, AWS provisioning, and migration of existing plans.

## Completion and Handoff

Implement the wrk change, packaging, and dotfiles adoption as separately reviewable changes. Run [acceptance](acceptance.md) against an isolated candidate package before publication.
Tests exercise the implemented commands, Git worktrees, actual Beads storage, and supported harness behavior.
Reviews focus on a demonstrated acceptance failure or material implementation risk; smaller improvements do not automatically expand release scope.
Publication, broad rollout, application edits, and private-data migration require their own authorization.

## Spec Completeness Checklist

- [x] Outcomes, first-release owners, and explicit deferrals are defined.
- [x] The interface and manual failure policy are small enough to implement independently.
- [x] End-to-end scenarios define observable success, required evidence, and safety limits.
- [x] Existing installation conventions, compatibility change, and rollback are recorded.
- [x] The local candidate implements the CLI, package, graph and skill workflow.
- [ ] Complete the remaining live harness checks before rollout.
