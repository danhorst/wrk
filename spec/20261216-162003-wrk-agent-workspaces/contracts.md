# First-Release Interface Contract

This is the small implementation target for [the spec](spec.md).
This contract targets the 2.6.0 candidate. Earlier releases can interpret unknown commands as interactive project searches.
Acceptance is defined by [real end-to-end scenarios](acceptance.md); this document has no parallel decision-engine validator.

## wrk Commands

```text
wrk --ensure --repo PATH --branch BRANCH --path DEST [--base REF] --json
wrk --context [--repo PATH] --json
wrk --register --repo WORKTREE_ROOT --json
wrk --capabilities --json
```

Exactly one headless operation is allowed and requires --json.
Dispatch headless requests before interactive initialization, project discovery or SSH agent synchronization.
Reject unknown, duplicate, missing or operation-inappropriate options, including mixed interactive and headless operations. Reserve --json for headless use so a misspelled operation with --json cannot enter the picker.
Reserve `beads` and `skill` in the first argument position and dispatch them before workspace flag parsing.
They own their trailing arguments, including Beads JSON flags, and never enter interactive setup.
Use the picker for projects with those exact names. Other interactive commands and text --version retain their interfaces.

### Ensure

DEST is the complete absolute path, chosen once by the caller and retained through retry.
Headless ensure does not derive a destination from cwd, WRK_WORKTREE_ROOT, or project scanning.
The workflow uses ROOT/ASSIGNMENT_ID/REPOSITORY_NAME, with a fresh lowercase UUIDv4 assignment ID for each assigned workspace.
Codex supplies ~/.codex/worktrees/ASSIGNMENT_ID/REPOSITORY_NAME when required by its host and attaches the checkout using the available Desktop facility before editing.
Other hosts select an allowed root explicitly; inability to reach/attach it stops the workflow rather than substituting the source checkout.

Resolve repository inputs from main or linked worktrees to the owning Git common directory.
Use the named directory (or actual cwd for implicit context) even inside a Git hook or another repository. Clear inherited Git repository, index, object store and worktree overrides before discovery and mutation.
Return absolute physical paths. Allow absent destination parents, but check existing ancestors before creating them. Reject a dangling symlink, a symlink at DEST or a path into Git administration data.
Preserve exact branch names, including slashes; do not fetch, expand branch-history shorthand, reset branches, or guess a similarly named remote branch.
The first release supports ordinary full, nonbare repositories; reject unsupported repository modes without fetching missing objects.
Treat case/Unicode aliases conservatively as conflicts, not proof of branch/path identity.
A new nested destination inside an existing worktree is a conflict.

Apply these simple rules under the repository's preparation lock:

1. Validate input, Git membership, existing identity records, requested branch, and destination.
2. If DEST is the actual Git-registered, wrk-managed, attached worktree for this repository/branch, return reused and preserve every local change.
3. Otherwise an existing destination, unregistered/inconsistent checkout, or branch checked out elsewhere is a conflict; do not overwrite or force Git.
4. For a missing branch, require a locally resolvable --base commit and create from its pinned OID with no upstream tracking.
5. For an existing free branch at an absent destination, omit --base; a supplied base is a conflict.
6. Create the worktree, verify its actual registration/branch/path, persist identity, then return created.

--base is creation-only: a matching managed workspace at step 2 is reused without re-resolving or comparing a supplied base.
This narrow rule lets identical concurrent creation requests converge without storing historical request tuples.
Preparation success reports a workspace, never editing ownership.
If Git or metadata persistence fails partway, report failure and preserved paths; no automatic transaction replay is required.

### Context and Registration

Context defaults to cwd; an explicit --repo may be a subdirectory of a worktree.
It reports actual Git root, branch, main/linked kind, and available identity without writes, index refresh, status scans, locks that create files, or service startup.
An existing readable directory outside Git succeeds with result not_in_repository and null repository/workspace. A broken .git marker, unreadable repository or Git execution error must not produce this result.
An unborn/detached checkout can be inspected, but ensure requires an attached branch with a commit.
A valid Git worktree without identity is unmanaged, with null workspace ID; no identity is allocated by context.
Invalid metadata or registration/backlinks is an error; do not fabricate or silently replace identity.

Register requires the exact existing Git worktree root; it adopts an inspected main/linked checkout without changing files, branch, or Git registration.
It assigns missing identity or returns already_registered after validation.
Refuse an unmanaged target with an active/ambiguous Git worktree lock; the operator resolves that state before adoption.
Ensure refuses an unmanaged existing target; the operator inspects it before using register.
Git-supported moves preserve identity; deleting/recreating a worktree produces a new workspace ID.
A normal clone has new repository identity; full directory copies including .git metadata are not supported identity migration.

### Local State, Concurrency, and Cleanup

Keep repository identity in COMMON_GIT_DIR/wrk/repository.json and workspace identity in WORKTREE_GIT_DIR/wrk/workspace.json.
Use version 1 records with schema_version and repository_id in both files and workspace_id in the workspace file. Generate independent lowercase UUIDv4 IDs locally.
Publish repository identity first. A repository record alone is valid because other worktrees may still be unmanaged. A workspace record without its matching repository record is a conflict, as are unreadable, malformed, symlinked or unsupported records. Never replace them during adoption.
Git establishes membership through the common directory, registered root and linked worktree backlink. On reuse, require all three to agree with the actual checkout.
Do not add tracked application files, copied .env values, a worktree inventory, or session/claim metadata there.
Use private atomic metadata writes under one repository lock, with a bounded ten-second wait and no lock takeover.
Use advisory file locking from Go without an external flock command.
A mutation child must retain exclusion if its parent dies; suppress hooks, implicit fetching, automatic maintenance, and runtime setup during provisioning.
External Git/filesystem changes are not serialized by this lock: revalidate and preserve conflicts.

No pending-preparation journal or abandonment command ships in this release.
After interruption, inspect git worktree list, branch state, and the exact destination; repair Git deliberately, then register a valid target or retry with the inspected existing branch and no base.
Do not reset, remove partial files, mint replacement IDs over corruption, or assume an unsuccessful response rolled back Git.

Remove the repository-wide `git worktree prune` pass from --clean. It can discard administration data for missing managed paths outside the scanned root.
Skip UUIDv4-rooted workflow subtrees before expanding legacy globs, including interrupted preparations. Exclude managed, locked, invalid or ambiguous worktrees before presenting candidates.
After selection, acquire the same repository lock and revalidate source membership, linked registration, path, branch and unmanaged state against the selection before removing anything. Skip changed or busy candidates with a diagnostic. Never hold the lock while waiting for picker input.
Remove automatic forced-removal fallback and perform branch/session teardown only after normal Git removal succeeds.
An unmanaged custom destination in a legacy cleanup layout must be inspected/registered before invoking cleanup; it has no journal-based protection.
No agent-exit hook cleans worktrees or releases tasks.

## Small JSON Surface

Headless --json calls emit one object and newline; diagnostics go to stderr.
Required keys are schema_version, operation, ok, result, repository, workspace, and error.
Success has error null; failure has result/repository/workspace null and error containing code, message, and nullable path.
Messages identify the failed step and what remains to inspect, without dumping environment/configuration secrets.

```json
{"schema_version":1,"operation":"ensure","ok":true,"result":"created","repository":{"id":"11111111-1111-4111-8111-111111111111","common_git_dir":"/example/repo/.git"},"workspace":{"id":"22222222-2222-4222-8222-222222222222","path":"/example/assigned","kind":"linked","branch":"codex/example","managed":true},"error":null}
```

Workspace id is null only when unmanaged; repository id may be null when no record exists.
Kind is main or linked; branch is null for detached/unborn context.
No dirty flag is needed: callers never infer assignment from cleanliness, and context need not scan working files.
Results are created/reused, registered/already_registered, context/not_in_repository, or capabilities for their respective operations.
Use the operation name without leading dashes, or null for usage errors with no unique headless operation.
The capabilities response is independent of cwd and has this shape:

```json
{"schema_version":1,"operation":"capabilities","ok":true,"result":"capabilities","repository":null,"workspace":null,"operations":["ensure","context","register"],"runtime_setup":false,"error":null}
```

Consumers require schema version 1 and ignore additional fields; implementation owns parser/schema tests alongside the actual code.

| Exit | Error code    | Meaning                                                                   |
| ---- | ------------- | ------------------------------------------------------------------------- |
| 0    | null          | Success, including readable context outside Git                           |
| 2    | usage         | Invalid command/option grammar, including missing --json                  |
| 3    | invalid_input | Invalid path, repository mode, branch, or creation base                   |
| 4    | conflict      | Existing/ambiguous target, metadata mismatch, or branch location conflict |
| 5    | busy          | Repository lock wait expired                                              |
| 1    | failed        | Git or I/O failure, with inspection guidance                              |

Without --json, a recognized headless operation exits 2 with empty stdout and a stderr usage message.

## Beads and Session Handoff

```text
wrk beads GRAPH --actor ACTOR BD_COMMAND [ARGS...]
```

For this release, require explicit --actor on every graph command, including reads; help/version need no actor.
This intentionally avoids a separate read/write command classifier.
Accept one nonempty actor of at most 255 UTF-8 bytes without control characters; managed agents use the literal agent-UUIDv4 actor from their handoff.
Keep manual actor names, but never fall through to Git username or environment-only BEADS_ACTOR.
Reject later actor overrides, clear inherited BEADS_, BD_ and GIT_ routing variables, and select bd and Dolt only for commands that use them.
Prefer a complete pair on absolute PATH entries. Fall back to both Homebrew opt binaries together. If unavailable, explain how to install them before creating any graph files.
Graph remains an explicit name under the configured workspace root; no repository discovery or per-application init is added.
Use the local preflight `wrk beads GRAPH --actor ACTOR --resolve-store`. Print the canonical absolute path of the existing graph’s .beads directory and a newline, without invoking bd, creating a store or starting Dolt.
Use the same resolver for preflight and execution. Require one graph name component, reject traversal and paths escaping the canonical BEADS_WORKSPACES root, and refuse missing stores for ordinary task commands.
The coordinator records this result once. Workers supply that same absolute BEADS_WORKSPACES root explicitly, compare the result with the handoff before graph access and stop on mismatch. Reject command-line database redirection and conflicting comment authors. This check assumes stable local configuration during a command.

Default to `~/.local/share/beads/workspaces`. Graph names match `[a-z][a-z0-9-]*`.
Only explicit `init` may create a graph. It refuses existing directories and initializes a private Git repository without a remote, using local Dolt server mode.
Pass `--sandbox` and per-write Dolt commits to bd. Preserve its exit status for callers, including 13 on revision conflict.
The `mermaid` operation renders a local export with labeled prerequisite and grouping edges.
Install Beads and Dolt separately. Help and store preflight work without them.

Use ordinary Beads 1.4.0 operations through the package.

```text
wrk beads GRAPH --actor ACTOR ready --json
wrk beads GRAPH --actor ACTOR update TASK --claim --json
wrk beads GRAPH --actor ACTOR show TASK --json
wrk beads GRAPH --actor ACTOR comments add TASK --file NOTE --author ACTOR --json
wrk beads GRAPH --actor ACTOR comments TASK --json
wrk beads GRAPH --actor ACTOR close TASK --reason REASON --if-revision REVISION --json
```

Use a full task ID from the selected graph. Check ready immediately before claiming new work. Claim one task at a time and verify the exact ID, assignee and in_progress status with show before working.
A claim arbitrates ownership. It does not freeze dependencies. Stop and report any newly discovered blocker without releasing the claim.
After an uncertain claim, the same actor and in_progress state confirm ownership. A different owner ends the attempt. Retry only after confirming the task is still open, unassigned and ready. An unavailable or ambiguous readback stops work.
Read comments explicitly: ordinary show does not include their bodies.
Record readable workspace associations and durable evidence; confirm the expected task/author/text before close.
Identical human comment duplicates are acceptable after uncertain retries; do not invent event IDs, staged evidence manifests, or a provenance-comment schema.
Before close, reread the exact task, require the same actor and in_progress status, and pass the fresh revision unchanged. Stop if the revision is missing or the guarded close conflicts.
Verify closed status with show, including after a lost close response. If already closed, do not close again or attribute an uncertain write to this actor. If still owned and in progress, inspect intervening changes and repeat the evidence and revision checks before an explicit retry. Otherwise stop for handoff.
A claim with pending evidence stays owned and open.
The workflow performs these explicit steps; wrk does not issue hidden follow-up writes or auto-discover session state.

## Distribution and Recovery

```text
wrk skill check
wrk skill install codex|claude|copilot
wrk skill uninstall codex|claude|copilot
```

Ship the Go executable, a single skill source and the Beads guide.
Do not link any harness during package installation.
Check and install verify the companion executable with null stdin, no controlling terminal and one five-second deadline.
Read its text `--version` first. Require a packaged release of at least 2.6.0 before invoking `--capabilities --json`.
Require the successful schema 1 envelope with all three operations and runtime_setup false.
A failed probe or missing skill leaves configuration unchanged.
A caller that may encounter older wrk must establish compatibility before invoking any new subcommand.

Install links `~/.HARNESS/skills/wrk-workspaces` to the shared source through the stable Homebrew opt path.
Preserve unrelated files, directories and symlinks. Repeat installation safely.
Uninstall removes only a link to that exact source, even when the source has disappeared. Run it before removing the package.
The workstation may opt into selected harnesses or provide a forwarding shortcut. The public commands work independently of that configuration.

Rollback disables the new workflow/links and keeps claims, evidence, worktrees, and identity files.
Continue an existing claim only with its exact retained actor or an explicit operator transfer.
Do not use an older cleaner on roots containing managed/custom workspaces; disabling guidance alone does not make old forced-cleanup behavior safe.
No hook trust changes, publication, database downgrade, remote synchronization, or private-data migration is part of this release.
