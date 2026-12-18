# Beads with wrk

Use `wrk beads` to work on one named graph from multiple Git repositories.
The command runs `bd` inside a private graph directory, regardless of the current project.
Neither the worktree commands nor the skill installer require Beads or Dolt.

## Create a graph

Install Beads and Dolt separately if needed. The example uses Homebrew. Installations with both executables on your PATH also work.
Choose an absolute storage root.
The default is `$HOME/.local/share/beads/workspaces`.
Each graph name starts with a lowercase ASCII letter and contains only lowercase letters, digits and hyphens.

```sh
brew install beads dolt
export BEADS_WORKSPACES="$HOME/.local/share/beads/workspaces"
graph=example
actor="agent-$(uuidgen | tr '[:upper:]' '[:lower:]')"
wrk beads "$graph" --actor "$actor" init
wrk beads "$graph" --actor "$actor" --resolve-store
```

Run `init` only for a new graph.
It creates a private workspace with a separate Git repository and no origin so a containing repository cannot supply a remote.
An existing directory, including a partial initialization, requires inspection.
The store preflight prints the canonical .beads directory without starting a server.
Record the path in the handoff and compare it on every resume and directory switch.

wrk looks for both `bd` and `dolt` in absolute directories on `PATH`. If either is missing, it looks for both under `$(brew --prefix)/opt`.
Graph commands clear inherited Beads and Git routing variables and reject database and directory overrides.
Pass the actor explicitly, even for reads.
A manual operator can supply a name.
Generate a new actor for each independent worker and retain that literal value for the life of the logical session.
A repeated claim with the same actor can succeed.
The actor identifies the caller for coordination and auditing. It provides no authentication.

## Claim and complete work

```sh
wrk beads "$graph" --actor "$actor" ready --json
task=example-123  # Replace with a full ready ID.
wrk beads "$graph" --actor "$actor" update "$task" --claim --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Check the exact task ID, assignee and `in_progress` status before editing.
After a claim, on resume and before closing, check for blockers on the full ID.

```sh
printf '%s\n' "$task" | wrk beads "$graph" --actor "$actor" blocked --flags --json
```

Require successful output with exactly one matching ID and `is_blocked: false`.
Stop and keep the claim intact if blocked or if you cannot verify the result.
If a response is lost, read back the task from the same graph before deciding whether to retry.
Stop if a different actor owns the task.

Write an association comment before the first edit, including the actor, repository and workspace IDs, paths and intended change.
Append another for each additional repository, then record durable evidence such as a commit, test command and result.
Use an absolute file path since the command runs in the graph directory.

```sh
wrk beads "$graph" --actor "$actor" comments add "$task" --file "$note" --author "$actor" --json
wrk beads "$graph" --actor "$actor" comments "$task" --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Check the exact author and text in the task's comments.
Keep the claim open and retain the note when evidence is pending.
Verify ownership and status again, then copy the latest decimal `revision` exactly, including any minus sign.

```sh
wrk beads "$graph" --actor "$actor" close "$task" --reason 'Acceptance verified' --if-revision "$revision" --json
wrk beads "$graph" --actor "$actor" show "$task" --json
```

Inspect a revision conflict before continuing.
After an uncertain close, check whether the task is already closed.
For a deliberate transfer, first coordinate with the previous owner and inspect their evidence.
Review `wrk beads "$graph" --actor "$actor" unclaim --help` and `reclaim --help` before choosing an explicit release.
Process exit and elapsed time alone never authorize a takeover.

## Dependencies and diagrams

```sh
wrk beads "$graph" --actor "$actor" dep add DEPENDENT PREREQUISITE --type blocks
wrk beads "$graph" --actor "$actor" mermaid > graph.mmd
```

Use blocking edges for execution prerequisites and parent-child edges for grouping.
On Beads 1.4.0 an open parent alone allows its child to appear in ready work.
An external prerequisite blocking the parent also blocks the child.
Keep optional dependencies off shared parents.
Mermaid renders direct blockers as solid arrows from prerequisite to dependent and other relationships as dashed labeled arrows.
Use `ready` for open tasks. For claimed tasks, `blocked --flags` includes inherited blockers even when the task still shows `in_progress`.

## Local storage and recovery

Beads manages a loopback Dolt SQL server for each graph on demand.
The port is recorded in `.beads/dolt-server.port` and persistent history lives under `.beads/dolt/`.
Loopback access may need sandbox permission and does not authenticate local clients.
The command enables Dolt auto-commit, disables automatic pushes through `--sandbox` and disables usage metrics.
Explicit publishing commands still require independent authorization.

```sh
wrk beads "$graph" --actor "$actor" dolt status
wrk beads "$graph" --actor "$actor" dolt stop
wrk beads "$graph" --actor "$actor" dolt start
wrk beads "$graph" --actor "$actor" backup init /absolute/private/backup/example
wrk beads "$graph" --actor "$actor" backup sync
wrk beads "$graph" --actor "$actor" backup status
```

Use a private backup location outside the graph, preferably on another disk.
Keep the graph's metadata.json and configuration with the Dolt-native backup.
Sync before upgrades. A local commit or exported issue list cannot replace a recoverable backup.

For suspected damage stop writers and the server, preserve a cold copy and inspect `.beads/dolt-server.log`.
Never repair a populated directory with forced initialization.
Only after confirming the graph and backup, `wrk beads "$graph" --actor "$actor" backup restore /absolute/private/backup/example --force` replaces that database.
Verify task ownership, comments and readiness afterward.
Avoid downgrading an upgraded database in place.
