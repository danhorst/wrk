# First-Release End-to-End Acceptance

These scenarios are the definition of done for [the first-release spec](spec.md).
They are pending implementation and belong in the next session's executable tests and live harness checks.
Do not mark them passed from prose, schemas, mocks of a future protocol, or old Beads-only experiments.

## Test Setup and Evidence

Use disposable full Git repositories, synthetic task data, isolated Beads storage, and private retained logs/artifacts.
Use the delivered command implementation and Homebrew-selected Beads/Dolt, not a reimplementation of their decisions.
Create two repository fixtures, two independent worker actors, and distinct assigned destinations under a supported root.
Use one explicit synthetic integration graph from all contexts; never select the real vita graph or initialize application stores.
Supply the fixture BEADS_WORKSPACES root explicitly in each worker's command environment and verify its canonical selected store against the handoff.
Keep Super and all application runtimes stopped throughout these tooling scenarios.

Capture actual commands, exit/results, tool/package versions, actors, repository/workspace IDs, selected store path, task ownership/status, and evidence artifacts.
For concurrency, capture both independent process results; one process issuing two sequential calls is not a race test.
Retain enough output/patches to assess the result before stopping the temporary server and removing disposable fixtures.
No task data, credentials, or local private logs are published.

## A1. Delivered Package and Side-Effect Boundary

Install the candidate wrk package in an isolated setup and run its compatibility probe, ensure, context, and register without a TTY.
Repeat dotfiles skill installation in disposable home directories.

Pass when the package advertises protocol 1, the portable skill resolves to one Homebrew-installed source, and repeated setup preserves unrelated configuration.
No picker, tmux/aoe attachment, agent launch, network fetch, application startup, .env copying, port allocation, or trust change occurs during headless commands.
An installed instruction or hook entry is not evidence of live execution.

## A2. Prepare, Reuse, and Identify a Real Worktree

From a main checkout, ensure a missing slash-containing branch at an explicit assigned path using a local base.
Call context from a subdirectory of the resulting linked checkout; repeat ensure from another worktree of the same repository.
Modify a tracked file and add an untracked file, then repeat reuse.
Move the checkout with supported git worktree move and inspect it again; separately remove/recreate a disposable worktree at the old path.

Pass when calls identify the correct actual root/branch, repository identity is shared, the created workspace ID is stable through reuse/move, dirty files remain byte-for-byte intact, and recreation gets a new workspace ID.
The branch has no unintended upstream, and no application .beads directory appears.
Explicit registration of an old valid checkout is repeatable and preserves its content.
Context outside Git succeeds as not_in_repository; invalid metadata yields an actionable error without replacement.

## A3. Concurrent Preparation and Conflicts

Race two independent ensure processes for the same repository/branch/destination with the same creation arguments.
Then try a foreign/nonempty target, a branch at another destination, a case/Unicode branch or destination alias, and a copied linked checkout pointing at another worktree's administration.

Pass when the identical race yields one Git worktree and one persisted workspace identity after any explicit busy retry.
Every conflicting attempt refuses without overwriting files, resetting branches, adopting foreign identity, or silently choosing another destination.
The successful ensure results do not authorize two independent editors to share that workspace.

## A4. Actual Agent Dispatch and Isolation

In the reference harness, have a coordinator persist handoff context and dispatch two independent editing workers with different actors, branches, and assigned worktrees.
Each worker reports its actor, canonical editing directory, wrk context, and selected graph/store before its first edit.
Have each create a different synthetic edit and inspect the other's tree.
Also dispatch a read-only researcher without provisioning an editing worktree.

Pass when each editor actually operates in its assigned/attached checkout, edits do not leak across worktrees, actors differ, and the researcher does not create resources.
Exercise a mismatched worker report or handoff (including a copied parent actor), missing assignment, wrong actual directory, and unavailable host attachment; the supported workflow stops before edits/task writes.
This tests coordinator/worker verification, not universal detection of a deliberately supplied wrong actor at the CLI.
Verify Codex's required root/attachment path; do not simulate attachment by changing a subprocess cwd.
A harness is advertised as verified only after this scenario and A7 run there.

## A5. One Graph, Real Claims, and Dependency Semantics

From two repository/worktree contexts, have two independent actors read the same explicit synthetic graph and race to claim one ready task.
Include an execution task blocked by a true prerequisite, a parent-child grouping, and a separate optional Mapper branch with its own unmet runtime prerequisite.

Pass when exactly one actor owns the contested task, the loser does not begin it, and repeating the winner's claim is treated as idempotence rather than another worker.
The truly blocked core task is absent from ready until its prerequisite closes; closing with recorded evidence unblocks it.
Verify the installed Beads parent-child semantics: an open parent alone does not block a child, but an external blocker on that parent does block the child.
Keep those inheritance rules explicit in the report; do not assume parent-child is an execution edge.
The optional Mapper prerequisites never block the core path, and its Super requirement does not start Super.
Mermaid still presents explicit blocking and grouping edges readably.

## A6. One Actor Across Repositories and Explicit Sharing

Have one logical worker operate in assigned worktrees from both repository fixtures using its retained actor.
Record both repository/workspace associations on its task and retain earlier evidence.
Separately assign two workers to one worktree with distinct responsibilities and one integration owner.

Pass when the cross-repository worker retains its actor while workspace IDs differ, all contexts reach the intended graph, and no extra store is initialized.
The explicitly shared team has one workspace ID and two actors; it still yields one owner if both contest the same task.
If the harness cannot support the intended context switch, report that limitation instead of claiming a new concurrent worker is the old session.

## A7. Deliberate Continuation and Lost Context

Interrupt a worker after it owns a task, then deliberately resume the same logical session from its exact durable handoff context.
Exercise the supported harness's compaction/context refresh and verify that context is actually retrievable afterward.
Start a fresh independent session/fork, including a child without native identity hooks.
Then test a missing/mismatched handoff, a changed graph root, and a context clear whose intent is ambiguous.

Pass when deliberate continuation retains actor, workspace association, and claim without a hook or identity conversion.
Fresh independent sessions get different actors.
Ambiguous cases stop for explicit recovery/handoff; they do not guess an actor, adopt the parent's identity, transfer ownership, or release a claim.
Restoring the correct retained note can resume the old session only after ensuring the old worker is no longer independently active.
Manual operator actor names still work when supplied explicitly; environment-only actors cannot authorize wrapper graph commands.

## A8. Uncertain Beads Results and Completion Evidence

Arrange a lost/failed response after a claim may have committed, then read the task from the same graph before deciding what to do.
Fail a comment append after a successful claim, retain the exact note/evidence, and retry through explicit readback.
Record evidence, confirm comment author/text, and close using a fresh owner/revision read.
Introduce a reassignment/revision change before close.

Pass when uncertainty never authorizes a second worker or automatic transfer, a claimed task with pending evidence stays owned/open, and eventual evidence is visible before close.
Identical comment duplicates after an uncertain result are acceptable.
Revision conflict stops close against a changed task; no force-close, automatic reopen, or claim release occurs.
No event-ID protocol or automated retry queue is needed to pass.

## A9. Process and Server Restart

Stop/restart the disposable Dolt service and launch new client processes using the same store and retained handoff.
Read tasks, comments, and ready state again; reread wrk context independently.

Pass when graph/task IDs, claims, dependencies, evidence, and workspace identities persist.
A server/process restart does not expire an agent claim or change the selected graph.
Verify against disk-backed state, not an in-memory client fixture.

## A10. Interrupted Git Preparation and Cleanup Safety

Interrupt real preparation during Git creation and between Git success and metadata publication; use a blocked child or injectable process boundary in the implementation tests.
Try the next command, inspect the preserved Git state, and deliberately repair/register/retry as appropriate.
Exercise the legacy cleaner against managed and UUID-rooted interrupted workflow paths, plus a dirty legacy candidate that normal Git removal refuses.

Pass when incomplete state is visible, files/branches survive, no identity is fabricated over corruption, and a surviving mutation child retains exclusion until it finishes.
No automatic replay/reset/removal/abandonment occurs.
The cleaner skips protected paths, never force-removes the dirty candidate, and does not tear down branches/sessions before successful removal.
Manual inspection is an expected first-release recovery step, not a failed automation requirement.

## A11. Rollback and Final Handoff

Disable the new workflow/skill wiring in an isolated setup while preserving the synthetic graph and worktrees.
Use an explicit retained actor to inspect/continue its existing claim and record the operator transfer path for a genuinely new owner.

Pass when rollback preserves task data, evidence, files, and identities and leaves unrelated harness configuration intact.
Do not exercise an old forced cleaner on protected roots or downgrade task databases to simulate rollback.

## Release Decision

The implementation session records pass/fail and evidence for A1–A11, with live-harness results identified separately from process-level integration tests.
Any advertised path must satisfy the scenarios it claims; unexecuted harness paths are labeled unverified.
A concrete failure of an included outcome blocks that path's release.
Automatic rebind, hook-driven recovery, universal false-context detection, and other deferred features are not added merely to make this release appear more automatic.
