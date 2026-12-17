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
Run only `wrk --version` first. Require a packaged release of at least 2.6.0 before using `wrk skill check` to verify the workspace protocol.
Run both probes with null stdin, no controlling terminal and a shared five-second deadline.
Require success, schema 1, operations ensure/context/register and `runtime_setup: false`.
If PATH selects another version, use the verified package's absolute `bin/wrk` for all calls or stop.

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

## Worker checks

Before claiming or editing, on each repository switch and after a resume, run `wrk --context --json` from the actual editor's working directory.
Require a managed checkout matching the handoff's path, branch and both IDs.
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
