---
name: wrk-workspaces
description: Prepare isolated Git worktrees with wrk, dispatch independent editors, and resume assigned work. Use for wrk workspace handoffs or explicit Beads execution tracking across repositories.
---

# Assign and resume work

Use the harness to dispatch workers. Read-only research needs no checkout.
Ordinary unassigned sessions need no assignment checks. An editor expecting an assignment must stop if the current instructions are absent or inconsistent.
A reminder, inherited context or visible worktree never grants permission to edit.
Apply the graph steps only to a workstream that explicitly uses Beads.
Keep requirements and acceptance in the reviewed spec. Do not import plans, publish data, or initialize application stores.

## Before using wrk

Check the executable in each worker's environment, including after a resume.
An older wrk can interpret an unknown flag as a picker search and try to update the SSH agent socket.
Pin one absolute executable for all calls. The examples use `wrk` for that path.
Run `wrk --version` first. Only for a packaged release of at least 2.6.0 run `wrk --capabilities --json`.
Use null stdin, no controlling terminal and one shared five-second deadline for the two probes.
Require both to succeed. Check schema 1, operation and result `capabilities`, `ok: true`, null repository, workspace and error,
operations including ensure/context/register and `runtime_setup: false`.

For structured verification require packaged 2.7.0 or later and the integer `workspace_verify: 1`.
For guarded registration require packaged 2.7.0 or later and the integer `guarded_register: 1`.
Check each required field before that operation. A missing unrelated capability does not block a supported one.
Stop on a malformed, missing or unsupported requirement, probe failure or timeout. A successful `skill check` alone is insufficient.
Never downgrade a requested structured check or retry agent registration without guards.

## Coordinator

1. Give each logical worker a fresh actor, including children with inherited history and researchers using Beads.
   Generate it once with `printf 'agent-%s\n' "$(uuidgen | tr '[:upper:]' '[:lower:]')"` and pass the literal result in the launch context.
   Subprocesses acting for a worker use its actor. Independent sessions and forks get new actors.
2. Assign each editor a branch, absolute destination and responsibility per repository.
   Use a fresh lowercase UUIDv4 for each assignment directory under the host's permitted root, followed by the repository name.
   Check existing work with `wrk --list` or the picker. Prefer `WRK_WORKTREE_ROOT` (default `~/.wrk/worktrees`) when allowed.
   A native harness may use its own root or creation flow. Never move an existing checkout to conform to a preference.
   In Codex Desktop, check the configured worktree root and attach the assigned checkout to the chat. Stop if attachment fails or is lost.
   In a CLI, launch the editor in the assigned directory and check continued access. Stop on launch failure or loss of the directory.
   Never fall back to the source checkout.
3. For a **new** branch run the following command with a local base. Omit `--base` for a free existing branch.

   ```sh
   wrk --ensure --repo "$repo" --branch "$branch" --path "$dest" --base "$base" --json
   ```

   Keep the destination fixed across retries. A reused worktree still needs an explicit continuation or sharing assignment, even when clean.
   Shared editors need distinct actors, disjoint responsibilities and one integration owner.
   A busy result allows a bounded retry. On partial failure inspect the exact path, branch and `git worktree list --porcelain`.
   After deliberate repair, an operator can adopt a verified checkout with `wrk --register --repo "$dest" --json`.
   Never force a checkout, reset, prune or discard changes to recover.
4. Save a private handoff in durable harness context or a named file outside disposable checkouts.
   Record the actor, current scope and edit targets per repository, branch, returned canonical path, repository ID and workspace ID.
   Retain this information outside the conversation so it survives compaction. Pass the exact current instructions to the assigned worker only.
   For Beads, record graph name, absolute BEADS_WORKSPACES root and the canonical store path from `wrk beads`.
   Pass the exact note location to the worker. Update it with full task IDs, evidence and pending retries.

## A new assignment to a native checkout

Only for an explicitly assigned native checkout without a workspace ID, compare the editor attachment, physical root,
common Git directory, attached branch and any repository ID from preflight with the coordinator's instructions.
Use `wrk --context --json` in the actual editor directory. Stop if the assignment is ambiguous or disagrees.
Never register a replacement when a previously assigned ID is missing or changed.

Retain the confirmed physical paths and branch. Require guarded registration support and run the following command,
adding `--expect-repository-id "$rid"` if the repository already has an ID.

```sh
wrk --register --repo "$root" --expect-common-dir "$common" --expect-branch "$branch" --json
```

Recheck the returned details against the independent expectations. Keep both IDs with the coordinator and harness,
then verify from the editor before claiming or editing. Discovery and inspection alone never authorize registration.

## Worker checks

Before claiming or editing, on each repository switch and after a resume, select the intended repository from the retained handoff.
Compare the literal actor and scope supplied at launch or explicit continuation with that handoff. Stop before graph access or edits if either is missing or differs. Never adopt a predecessor's actor from a note.
Check each intended edit target against the agreed scope and root. Check the actual editor directory and, in Codex Desktop, its attachment. Use the saved physical root, branch and both IDs.
Never derive expectations from the checkout under test. Run from the actual editor's working directory.

```sh
wrk workspace verify --path "$root" --branch "$branch" --repository-id "$rid" --workspace-id "$wid" --json
```

Inspect the verification tool's own exit status and JSON. Require exit 0, `ok: true`, operation `workspace.verify`, result `matched` and the assigned managed checkout.
A host can report a requested directory that no longer exists or exit successfully after denying a tool call.
Stop on a denied call, missing result, failure or timeout. Recheck after external changes.
For the explicit manual 2.6 workflow only, run `wrk --context --json` and compare the managed path, attached branch and both IDs yourself.
Report the match and actor to the coordinator. A subprocess changing directory does not move the editor.

## Recover an assignment

- After resume or compaction, recover the exact current instructions from the harness or the named private note. Never search for a recent note.
  Repeat the executable, attachment, workspace and applicable task checks before any edit or task write, even if the earlier check succeeded.
- If instructions are missing, superseded or ambiguous, stop and ask the coordinator to reissue them. A clean checkout, copied actor or successful shell check cannot resolve a lost assignment.
- After a clear, fork, fresh start or possible overlap, require a new coordinator decision. A new worker needs a fresh literal actor and explicit scope.
  Keep the old actor only for a deliberate continuation after the coordinator confirms the predecessor is no longer independently active.
- Never recover identity from an environment variable, branch, pane, assignee or hook payload. A lost reminder does not cancel an assignment.
  Leave existing claims untouched until ownership and routing are verified.

## Before handoff

Record the actual changes, test evidence, outstanding risks and pending retries in the retained handoff.
Report what remains open to the coordinator. Ending a turn does not close a task, release a claim or authorize cleanup.

## Explicit Beads work

Skip this section unless the workstream explicitly adopted Beads. Installed tools, inherited routing or repository contents do not select a graph.
Supply the coordinator's absolute BEADS_WORKSPACES root in every command environment.
Compare the graph name, root, canonical store and full task IDs with the coordinator's current instructions. Stop on any mismatch. Use the confirmed actor and require the preflight result to match the recorded store before accessing the graph.

```sh
wrk beads "$graph" --actor "$actor" --resolve-store
```

Only after the store matches, read each active full task ID with `wrk beads "$graph" --actor "$actor" show "$task" --json`.
Confirm the exact ID, assigned actor and `in_progress` status. For each owned task also check for inherited blockers.

```sh
printf '%s\n' "$task" | wrk beads "$graph" --actor "$actor" blocked --flags --json
```

Require success and exactly one row with the same full ID and `is_blocked: false`. Stop on a blocker, unsupported check or uncertainty. Keep the claim intact.
An in-progress issue can inherit a blocker without changing its owner or status. The ready list excludes in-progress work.
For new work, list ready tasks with `wrk beads "$graph" --actor "$actor" ready --json`.

Choose a ready task by full ID, then claim and read it back.

```sh
wrk beads "$graph" --actor "$actor" update "$task" --claim --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Check the exact ID, your assignee, `in_progress` and the blocker flag as above before proceeding.
After a lost response read the same task before retrying. Retry a claim only if still open, unassigned and ready.
Never transfer or release a claim automatically.

Before the first edit, write an association comment naming the actor, repository and workspace IDs, paths and intended changes.
Append a new association when crossing repositories. Before closing, append durable evidence such as a commit and the test command and result.
Use an absolute private note path since `wrk beads` changes directory.

```sh
wrk beads "$graph" --actor "$actor" comments add "$task" --file "$note" --author "$actor" --json
wrk beads "$graph" --actor "$actor" comments "$task" --json
```

Confirm the expected author and text on that task after each append.
If uncertain, retain the note and read comments before retrying. Keep the claim open while evidence is pending.

Reread the task and verify owner, status and blocker flag again. Pass its fresh decimal `revision` unchanged, preserving integer precision.

```sh
wrk beads "$graph" --actor "$actor" show "$task" --json
wrk beads "$graph" --actor "$actor" close "$task" --reason "$reason" --if-revision "$revision" --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Verify closed status even after a lost response. Never close again if already closed.
On a revision conflict or unreadable result, stop and inspect. Retry only after reviewing changes and repeating the evidence, ownership and revision checks.
