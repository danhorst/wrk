# wrk

Find a Git project with [fzf](https://github.com/junegunn/fzf), open it in a persistent tmux session, and return to it later from your terminal or over SSH.
Use a second session for a server, or give a branch its own Git worktree.

```sh
brew install danhorst/tap/wrk
wrk                       # Pick a project
wrk webapp                # Start with a search
wrk webapp fix-login      # Open a branch in its own worktree
```

By default, wrk looks for repositories under `~/git/<organization>/<project>`.
For example, `~/git/acme/webapp/.git` appears as `acme/webapp`.
Set `WRK_PROJECT_ROOT` to the directory above your organization folders to use another layout.

**Beads and Agent of Empires are optional.** You can use the picker, manage worktrees and prepare isolated checkouts for agents without either tool.
Installing wrk leaves your agent configuration alone.

## Pick a session

Press Enter to create or resume a session. If the project already has named sessions, choose one or start a new one.
Inside tmux, wrk switches clients. Outside tmux, it attaches you to the session.

| Key in the project picker | Action |
| --- | --- |
| `Ctrl-T` | Name another session in the same directory. This works well for a development server. |
| `Ctrl-O` | Pick a local or remote branch, or choose `[new]` to create one from HEAD. |
| `Ctrl-X` | Browse live sessions across projects. |
| `Ctrl-D` | Choose a session to end and confirm. Also works in the session pickers. |

Use `wrk --kill [query]` to go straight to the termination picker.
Ending a session leaves its branch and files on disk.

The picker shows `◆` for attached sessions, `◇` for idle sessions and a blank for no session.
[Agent of Empires](docs/aoe.md) adds `✖` for errors, `●` for input requests and `◐` for running agents.
A project shows the most urgent state across its sessions and worktrees.

## Work on a branch

`wrk webapp fix-login` checks out the local branch, tracks it from `origin` if available, or creates it from HEAD.
For `acme/webapp`, the checkout lives at `~/.wrk/worktrees/acme/webapp/fix-login`.
Slashes in a branch name become hyphens in the directory name. Git keeps the original branch name.

Interactive worktrees inherit a copy of the project's `.env` when they lack their own.
Treat the copy as sensitive. Changes do not sync back.
wrk replaces the parent’s `WRK_PORT` with a port between 3000 and 9000, checking other worktrees and local listeners with `lsof`.
If [mise](https://mise.jdx.dev) is installed, wrk runs `mise trust` for interactive checkouts. Otherwise, use your usual environment loader.

### Review and remove worktrees

- `wrk --list` shows worktrees, branches, ports and session states.
- `wrk --clean` preselects merged branches for review. Unmerged branches require explicit selection in a separate prompt.

The picker and `wrk --list` include each known project's Git worktrees, even outside `WRK_WORKTREE_ROOT` and without wrk registration.
Rows show the repository, branch or detached state, and full path. A missing checkout stays visible as unavailable.
Git can show where a checkout lives, but it cannot tell you whether an agent is working there.

On a **[worktree]** row, press **Ctrl-T** or Enter and choose a fresh name to inspect that checkout in a separate tmux shell.
This also uses plain tmux when your project backend is aoe. A name collision prompts again.
Inspection leaves existing sessions alone and skips branch creation, registration, environment copying and trust setup.
The shell shares the checkout's files with anyone working there. Choose the project row for branch creation or session management.

The cleaner skips managed workspaces, locked worktrees and UUID assignment directories.
It rechecks each selection and asks Git to remove the checkout without force.
After removal, it tries `git branch -d` and ends the matching session.
Inspect and register interrupted custom workspaces before cleanup. Older versions lack these protections.

## Prepare a workspace for an agent

The JSON commands use local Git. They skip the picker, session setup, remote fetches, environment copying and tool trust.
From a repository, choose a branch and an absolute destination once per assignment.

```sh
repo=$(git rev-parse --show-toplevel)
assignment=$(uuidgen | tr '[:upper:]' '[:lower:]')
dest="$HOME/.wrk/worktrees/$assignment/$(basename "$repo")"
wrk --ensure --repo "$repo" --branch feature/search --base HEAD --path "$dest" --json
wrk --context --repo "$dest" --json
```

Keep the destination for retries. Repeating the same assignment reuses a matching managed checkout and preserves edits.
Omit `--base` to use an existing free branch.
Check the reported path, branch, repository ID and workspace ID before assigning an editor.
Creating a checkout grants no task ownership.

Use `wrk --register --repo PATH --json` to adopt an inspected checkout at its exact root.
The IDs live in Git administration directories and survive a worktree move.
After an interruption, inspect the destination, branch and `git worktree list --porcelain` before retrying.
See the [protocol and exit codes](spec/20261216-162003-wrk-agent-workspaces/contracts.md) or run `wrk --capabilities --json`.

### Verify an assignment

From the editor's working directory or a subdirectory, compare the checkout with the assignment saved during preparation.
Use the physical root, exact local branch and both lowercase UUIDv4 IDs from the handoff.

```sh
wrk workspace verify --path "$root" --branch "$branch" \
  --repository-id "$rid" --workspace-id "$wid" --json
```

`--path` is an expectation. Verification always reads the current checkout and accepts no `--repo` override.
A match returns `workspace.verify` with result `matched` and the current context.
A tuple mismatch lists the differing fields in `error.mismatches` using `path`, `branch`, `repository_id` and `workspace_id`.
Exit codes are 1 for Git or I/O failures, 2 for usage, 3 for invalid expectations and 4 for conflicts.
Stop on failure. Replacing the saved values with the current checkout's IDs would defeat the check.
Use the picker without a query for a project named `workspace`, `harness`, `skill` or `beads`.

For a newly assigned native checkout without a workspace ID, confirm the physical root, common Git directory and branch against the assignment.
Retain those values before registration. Include `--expect-repository-id "$rid"` whenever the repository already has an ID.

```sh
wrk --register --repo "$root" --expect-common-dir "$common" --expect-branch "$branch" --json
```

The guards apply to new and existing registrations under the preparation lock.
External Git commands can still change a checkout. Check the returned details, retain the IDs and verify again before editing.
Never register a replacement to recover a stale assignment.

Automated callers must pin one packaged executable and check `--version` before `--capabilities --json`.
The [skill](skills/wrk-workspaces/SKILL.md) describes the 2.6 baseline and the separate 2.7 requirements for `workspace_verify: 1` and `guarded_register: 1`.

### Install the optional agent skill

The [workspace skill](skills/wrk-workspaces/SKILL.md) covers assignment, handoff and optional task tracking.
With a release of wrk 2.6.0 or later, select `codex`, `claude` or `copilot` for each installation.

```sh
wrk skill check
wrk skill install codex
wrk skill uninstall codex
```

Homebrew provides a shared source under `$(brew --prefix wrk)/libexec/skills/wrk-workspaces`.
Standalone releases extract the embedded skill under `~/.local/share/wrk/skills/wrk-workspaces` on request.
Uninstall removes only the matching link. Uninstall the skill before removing wrk.

### Set up a harness profile

To manage the manual skill with a packaged 2.7 build, select one profile per command using `codex`, `claude` or `copilot`.

```sh
wrk harness install codex
wrk harness check codex
wrk harness uninstall codex
```

**All targets currently use the manual workflow.** Installation links the workspace skill.
It leaves host settings, trust, hooks, worktree roots and retention alone.
The read-only check reports the selected profile, skill, protocol and unverified host behavior.
It exits nonzero for a missing, changed or incompatible skill or a failed compatibility probe.
A successful check cannot establish that a host loaded the skill or delivered a reminder.
[Live acceptance](spec/20261217-220202-wrk-assignment-recovery/stage4-results.md) is still incomplete for editor dispatch and recovery on every host.
If the editor cannot run verification or return its result, stop before making changes or claiming work.
The empty `hook_adapters` map in `wrk --capabilities --json` means no adapter has passed the live release checks.

Keep the assignment in the harness or a named private note outside the checkout. After resume or compaction, recover those exact instructions and verify from the actual editor before continuing.
After a clear or fork, get a fresh coordinator decision. Follow the [recovery and handoff checklist](skills/wrk-workspaces/SKILL.md#recover-an-assignment).

#### Upgrading profiles from 2.6

| Target | Default profile | Absolute override |
| --- | --- | --- |
| `codex` | `~/.codex` | `CODEX_HOME` |
| `claude` | `~/.claude` | `CLAUDE_CONFIG_DIR` |
| `copilot` | `~/.copilot` | `COPILOT_HOME` |

In 2.6, standalone skill commands always targeted the default profile. In 2.7, targeted `skill` and `harness` commands use the override when set.
Check the selected profile with `wrk skill check codex` or `wrk harness check codex`. Bare `wrk skill check` still probes only the executable.
Existing links stay in place. For example, use `env -u CODEX_HOME wrk skill uninstall codex` to remove a default Codex link while a custom profile is selected.
Use an absolute, dedicated profile directory with safe ownership and permissions. Invalid overrides fail without falling back to the default.

Harness installation records a link it creates in the profile's private `.wrk-workspaces/skill-link.json` receipt.
Harness removal preserves independent skill installations and refuses replaced links.
If wrk is unavailable, compare the receipt with the target and identity of `skills/wrk-workspaces` in that profile before manually removing the unchanged symlink and its receipt.
Leave the shared source and any unrelated entries intact.

## Optional integrations

### Beads

Use [Beads](docs/beads.md) to coordinate tasks across repositories.
Only `wrk beads` uses the graph tools. Installing them never selects a graph or claims a task.
For example, to query an existing graph named `example` from a new session, run

```sh
brew install beads dolt              # Skip if both tools are already available
actor="agent-$(uuidgen | tr '[:upper:]' '[:lower:]')"
wrk beads example --actor "$actor" ready --json
```

Keep the same actor for that session. Give independent workers distinct actors.
See the [Beads guide](docs/beads.md) for graph creation, claims, evidence, diagrams and recovery.
`wrk beads --help` works without the tools.

### Agent of Empires

Set `WRK_BACKEND=auto` to use `aoe` when available and fall back to tmux otherwise.
Set `WRK_BACKEND=aoe` to request it explicitly and receive a warning if unavailable.
See [Agent of Empires setup](docs/aoe.md) for shell sessions, SSH forwarding and worktree ownership.

### Notes and vaults

```sh
touch "$HOME/notes/.wrk-vault"
export WRK_VAULT_ROOTS="$HOME/notes:$HOME/vaults"
```

Each entry can be a marked directory or a folder of marked directories one level down.
Vaults appear with 📓 and open in plain sessions. Use `Ctrl-T` for another named session in the vault.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `WRK_PROJECT_ROOT` | `~/git` | Root of the two-level project search |
| `WRK_WORKTREE_ROOT` | `~/.wrk/worktrees` | Interactive worktree root |
| `WRK_BACKEND` | `tmux` | Session backend, also accepts `auto` or `aoe` |
| `WRK_AOE_SHELL_TOOL` | `shell` | Custom aoe agent for shell sessions |
| `WRK_VAULT_ROOTS` | unset | Colon-separated vaults or folders |
| `WRK_VAULT_MARKER` | `.wrk-vault` | Marker filename |
| `BEADS_WORKSPACES` | `~/.local/share/beads/workspaces` | Storage root for named graphs |

tmux session names use the project basename, with punctuation replaced by underscores.
For example, `acme/webapp` and branch `fix-login` produce `wrk-webapp__fix_login`.
Repositories with the same basename can share a session name. Vaults use the `wrk-vault-` prefix.

## Build from source

Use Go 1.25 or newer and run `make build`. The output is a single executable at `./wrk`.
Run `./wrk --version` to see the Git revision and dirty state recorded at build time.
Use Git for repository operations, tmux and fzf for interactive sessions, and tree for previews.

`make test` runs Go tests, vet, Bats and the Ruby workspace suite without Beads.
`make integration` adds the disposable graph suite with Homebrew Beads and Dolt.
For a separate Claude Code startup check, run `CLAUDE_BIN=/absolute/path/to/claude ruby tests/claude_integration.rb`.
It uses a temporary user profile and `--init-only` without a model turn. The test checks hook invocation and isolation, leaving model delivery unverified.
See the [changelog](CHANGELOG.md) for release notes.
