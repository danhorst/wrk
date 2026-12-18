---
name: wrk-workspaces
description: Prepare isolated Git worktrees with wrk, dispatch independent editors, and resume assigned work. Use for wrk workspace handoffs or explicit Beads execution tracking across repositories.
---

# Assign and resume work

Use the harness to dispatch workers. Read-only research needs no checkout.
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
   For Codex use `$HOME/.codex/worktrees/UUID/REPO` and attach the checkout to the chat with the Desktop worktree facility.
   If attachment is unavailable or fails, stop. Never fall back to editing the source.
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
   Record actor, responsibilities and each branch, returned canonical path, repository ID and workspace ID.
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
Check the actual editor directory and, in Codex Desktop, its attachment. Use the saved physical root, branch and both IDs.
Never derive expectations from the checkout under test. Run from the actual editor's working directory.

```sh
wrk workspace verify --path "$root" --branch "$branch" --repository-id "$rid" --workspace-id "$wid" --json
```

Require success with operation `workspace.verify`, result `matched` and the assigned managed checkout.
Stop on any failure or timeout. Recheck after external changes.
For the explicit manual 2.6 workflow only, run `wrk --context --json` and compare the managed path, attached branch and both IDs yourself.
Report the match and actor to the coordinator. A subprocess changing directory does not move the editor.

On deliberate continuation, use the retained actor only after confirming that the old worker is no longer independently active.
Check current ownership of any active tasks. Stop on missing context, ambiguous session resets, a copied parent actor, or mismatched assignments.
Ask the coordinator for an explicit handoff if the original note is unavailable.
Never recover identity from an environment variable, assignee, branch or pane. Keep one actor across all assigned repositories.

## Explicit Beads work

Supply the absolute BEADS_WORKSPACES root in every command environment.
Use the graph and literal actor from the note. Require the preflight result to match the recorded store before accessing the graph.

```sh
wrk beads "$graph" --actor "$actor" --resolve-store
wrk beads "$graph" --actor "$actor" ready --json
```

For new work choose a ready task by full ID, then claim and read it back.

```sh
wrk beads "$graph" --actor "$actor" update "$task" --claim --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Require the exact ID, your assignee and `in_progress`. Stop on a competing owner or a new blocker.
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

Reread the task and verify owner and status again. Pass its fresh decimal `revision` unchanged, preserving integer precision.

```sh
wrk beads "$graph" --actor "$actor" show "$task" --json
wrk beads "$graph" --actor "$actor" close "$task" --reason "$reason" --if-revision "$revision" --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Verify closed status even after a lost response. Never close again if already closed.
On a revision conflict or unreadable result, stop and inspect. Retry only after reviewing changes and repeating the evidence, ownership and revision checks.
