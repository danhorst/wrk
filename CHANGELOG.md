# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.7.0] - 2026-12-20

### Added
- The picker and `wrk --list` discover Git worktrees of known projects, including unregistered checkouts and those outside `WRK_WORKTREE_ROOT`.
- Press Ctrl-T on a worktree to inspect it in a fresh tmux shell. Inspection leaves existing sessions, registration, environment files and trust settings alone.
- `wrk workspace verify` checks the editor's current checkout against the saved path, branch, repository ID and workspace ID. Guarded `--register` checks a native checkout against the expected Git common directory, branch and optional repository ID.
- `wrk harness install|check|uninstall` manages the manual workspace skill for Codex, Claude Code and GitHub Copilot CLI. Editor dispatch and recovery remain unverified. No hooks or edit guards are activated.

### Changed
- `workspace` and `harness` are reserved command names. Use the picker without a query for projects with those names.
- Targeted `wrk skill` and `wrk harness` commands honor `CODEX_HOME`, `CLAUDE_CONFIG_DIR` or `COPILOT_HOME`. Earlier skill links remain in the default profile. Unset the override to check or remove a default link.
- For opted-in Beads work, the skill now checks inherited blockers on claimed tasks before continuing.

## [2.6.0] - 2026-12-17

### Added
- Headless `--ensure`, `--context`, `--register` and `--capabilities` commands with JSON output and local worktree IDs.
- Optional `wrk beads` integration for named graphs, explicit actors and Mermaid export. It finds `bd` and `dolt` on PATH or through Homebrew.
- `wrk skill` for per-harness installation and removal, independent of Beads.
- The `wrk-workspaces` skill for assigning agent worktrees and coordinating optional Beads claims across repositories.

### Changed
- `--clean` protects managed workspaces, rechecks selections and preserves sessions and branches when Git refuses removal. Automatic pruning and forced removal are disabled.
- wrk now ships as one Go executable with embedded help and skill content. Manual builds require Go 1.25+. Ruby and jq are no longer runtime dependencies.

## [2.5.1] - 2026-09-16

### Fixed
- Creating a worktree from a branch name containing a slash (e.g. `feature/foo`) now checks out that real branch and tracks its upstream correctly. The worktree directory still uses a hyphenated name for filesystem/tmux safety, but that sanitized form was leaking into the git branch name itself, so `git push`/`git status` inside the session referred to a branch that didn't exist on the remote

## [2.5.0] - 2026-09-01

### Changed
- The session backend defaults to plain tmux. `aoe` is used only when `WRK_BACKEND` is `aoe` or `auto`, where `auto` picks `aoe` when both `aoe` and `jq` are present and falls back to tmux otherwise. This reverses the 2.4.0 default, where an installed `aoe` won unless `WRK_BACKEND=tmux`; `auto` preserves that detect-and-fall-back behavior for a shell config shared across machines. An unrecognized value now warns and uses tmux rather than reverting to detection

## [2.4.0] - 2026-08-29

### Added
- `WRK_BACKEND` selects the session backend instead of leaving it to detection: `auto` (the default) uses `aoe` when `aoe` and `jq` are both present and plain tmux otherwise, `tmux` forces plain tmux even on a machine with `aoe` installed, and `aoe` requires it. An explicit `aoe` that can't be honored warns on stderr and falls back to tmux rather than leaving `wrk` unusable; an unrecognized value warns and reverts to `auto`. Until now an installed `aoe` always won and there was no way to keep using plain tmux sessions

## [2.3.0] - 2026-08-07

### Added
- `wrk` warns on stderr when `aoe` is on `$PATH` but its `config.toml` has no `environment = ["SSH_AUTH_SOCK"]` passthrough entry. Without it a session silently never receives the forwarded SSH agent socket, and the first symptom is `git push` failing inside the session with nothing pointing back at the cause

## [2.2.0] - 2026-08-07

### Added
- `wrk --kill [query]` opens a picker over every live session where enter terminates the highlighted one, with the same confirmation prompt the hotkey uses. A query argument pre-fills the search. Terminating was reachable only as a hotkey inside a picker you had to already be in, so ending a session meant opening the project picker first
- `wrk --version` marks a build run from a checkout rather than an installed one: `2.1.1+dev.<sha>`, with `.dirty` appended when `wrk` itself has uncommitted edits. An installed build still prints a bare version. `scripts/pre-release` reports the same string in its `status` and `on` output, so which build is live is answerable without inspecting symlinks. The marker is derived from git at `--version` time — nothing is written into the file, and `VERSION` stays the bare literal that `scripts/release` rewrites
- `ctrl-d` in the project picker terminates the highlighted project's session. With one session it kills it directly; with several it drops into a picker scoped to that project, rather than guessing which one you meant. The project picker was the one picker where terminate was neither bound nor advertised

## [2.1.1] - 2026-08-07

### Fixed
- Opening a project whose aoe session sits in the trash no longer fails with `wrk: aoe created no session for '<title>'`. aoe's duplicate check compares title and path across trashed records too, so while the twin was there `aoe add` was a no-op that exited 0 — wrk saw no session, and the state was unrecoverable short of emptying the trash by hand. wrk now restores the trashed record and attaches to it. `ctrl-d` followed by reopening the project therefore returns the same session with its transcript rather than a fresh one; `--clean` and `aoe remove --purge` remain the ways to be rid of it
- The error above, when it can still happen, carries aoe's own explanation. `aoe add` declines on stdout, which the call site sent to `/dev/null`, so the only thing left was wrk's generic line
- Worktree sessions appear in their project's session picker again, and contribute their status glyph to the project row. aoe records a worktree session's main repo from libgit2's `workdir()`, which always ends in a slash, so the key wrk grouped on never equalled the project's own path and every picker dropped the row. Both paths read out of `aoe list --json` now have a trailing slash trimmed, which is how aoe compares them itself
- wrk no longer applies its tmux options to the wrong pane. It resolved an aoe session's tmux name by the `_<id8>` tail alone, but aoe hangs paired terminals (`aoe_term_`), container terminals (`aoe_cterm_`), and tool panes (`aoe_tool_`) off that same id under the same `aoe_` prefix — and `tmux list-sessions` sorts by name, so an auxiliary session could win. `allow-passthrough` and `remain-on-exit` then landed on a terminal instead of the agent, and the attached indicator read from it too. Those three prefixes are now excluded, as aoe excludes them internally
- Project, vault, and worktree roots are resolved to their physical paths at startup. aoe canonicalizes every path it stores, so a `WRK_PROJECT_ROOT`, `WRK_WORKTREE_ROOT`, or vault root reached through a symlink came back spelled differently and matched nothing: sessions were missing from the pickers, `--clean` left records behind, and opening a project failed outright. A symlinked `<org>` or `<repo>` directory inside a real root is still not resolved

## [2.1.0] - 2026-08-06

### Added
- `ctrl-d` in either session picker terminates the highlighted session after a confirmation prompt. Both pickers now loop rather than exiting, so the list re-primes after each kill and several sessions can be cleared in one pass. Under `aoe` this is a plain `aoe remove`: the record goes to the trash and `aoe session restore` brings it back, while the worktree and branch are left for `--clean`. Without `aoe`, the tmux session is killed outright. Until now the only teardown path was `--clean`, which could not reach a session whose worktree you wanted to keep

### Fixed
- `--clean` now purges trashed session records rooted in a worktree it removes, not just live ones. `aoe_purge_worktree` read the same row cache the pickers do, which has the trash subtracted, so a session ended with `ctrl-d` survived the removal of the directory it named. Nothing else collected it: aoe's retention sweep runs only inside the `aoe serve` daemon, and wrk filtered the record out of every picker for the same reason the purge missed it. The unfiltered rows are now kept alongside the filtered ones and the purge reads those
- `wrk` no longer prints `awk: newline in string` on every invocation when aoe's trash holds two or more sessions. The trashed ids were passed to awk through `-v` one per line, and the awk macOS ships warns on each embedded newline in a `-v` value; they are now space-separated, which ids cannot contain. Cosmetic, but `ctrl-d` puts a session in the trash every time it is used, so the noise would have become permanent

## [2.0.0] - 2026-08-04

### Added
- Interoperability with [Agent of Empires](https://github.com/agent-of-empires/agent-of-empires) (`aoe`). When `aoe` is on `$PATH` it owns session lifecycle: wrk still discovers projects, picks branches, and provisions worktrees, then calls `aoe add` instead of `tmux new-session`, so sessions appear in the aoe TUI, web dashboard, and status polling. Worktree sessions launch `claude`; project and vault sessions still open a shell. The `<org>` directory becomes the aoe group and `<repo>`/`<repo>-<branch>` the session title
- `jq` is now a dependency, used to read `aoe list --json`
- `WRK_AOE_SHELL_TOOL` names the `aoe` custom agent used for shell sessions (default `shell`). `aoe` validates `--cmd` against its own agent allowlist and rejects a bare shell, so non-worktree sessions run through a custom agent declared in its config; `wrk` exports `SSH_AUTH_SOCK` before handing off so a bare `environment = ["SSH_AUTH_SOCK"]` passthrough forwards the agent symlink without hardcoding a path
- On every attach, wrk sets `allow-passthrough` on the aoe session and narrows `remain-on-exit`. `aoe` leaves `allow-passthrough` alone for anyone who has a `~/.tmux.conf`, on the assumption they manage it themselves, which broke key and escape-sequence handling in `claude` sessions. Its `remain-on-exit on` left a dead, unclosable pane behind every session that ended normally; wrk now sets `failed` for agent sessions, so the pane survives only a non-zero exit and a crashed run stays readable, and `off` for shell sessions, where a bare `exit` reports the last command's status and would tombstone at random. Both options are re-applied on each attach because `aoe` rebuilds them whenever it restarts a stopped session
- Live status indicators in every picker and `--list`: `✖` error, `●` waiting on you, `◆` attached, `◐` working, `◇` idle or stopped. A project row shows the most urgent indicator among its own sessions and its worktrees', so a branch waiting on input outranks an attached session elsewhere in the project. The three agent states come from the status file `aoe`'s hooks write, which the agent itself updates, so they stay current whether or not the aoe TUI or web dashboard is running. Without `aoe`, rows are `◆`, `◇`, or blank as before

### Changed
- **BREAKING** — under `aoe`, sessions are identified by path rather than by name, so the `wrk-<repo>__<label>` scheme does not apply and existing `wrk-*` sessions are not adopted. Worktrees created by earlier versions stay on disk and keep working, but have no aoe session record; kill and recreate the sessions once after upgrading. Without `aoe` installed, behavior is unchanged
- wrk keeps ownership of the worktrees it creates. They stay at `$WRK_WORKTREE_ROOT/<org>/<repo>/<branch>` and aoe adopts them as `managed_by_aoe: false`, so aoe never moves or deletes one — which also preserves the `<org>` path component that aoe's own `worktree.path_template` has no token for
- `--clean` purges the aoe session record before removing a worktree, so its `on_destroy` hooks still see a live checkout and no orphan row is left behind
- Session handling is routed through one of two interchangeable backends — `tmux` or `aoe` — chosen once at startup instead of re-decided at each call site. The pickers, indicators, and cleanup paths existed in two parallel copies, one per mode, which is now a single implementation over a shared row format

### Performance
- Project picker startup drops to roughly half its previous cost with `aoe` installed, and to a third without it, by resolving each row through in-process parameter expansion rather than a command substitution per project, and by fetching the session list once per run instead of once per indicator

### Fixed
- `allow-passthrough` now actually reaches sessions wrk creates itself, which Claude Code needs for key and escape-sequence handling. Two separate faults hid it: from inside tmux the option was set against a session target, but `allow-passthrough` is a window option, so tmux answered "no such window" and the trailing `|| true` reported success (since 1.6.3, when exact `=` targeting was introduced); from outside tmux it was set after a blocking `tmux new-session`, so it only ran once the session was detached again (since 1.6.0). Sessions are now created detached, given the option against the window, and attached afterwards. It lands on the session's first window, so a window opened later still needs its own
- Under `aoe`, a session trashed in the TUI is no longer resurrected when you reopen its project. `aoe list` reports trashed records and its JSON carries no field to tell them apart, so wrk now subtracts the trash explicitly
- Under `aoe`, a worktree session is matched to its project through aoe's own record of the repo it was cut from, rather than by testing whether its path sits under `$WRK_WORKTREE_ROOT/<org>/<repo>/`. The old test silently stopped grouping if either tool's layout changed
- The branch picker no longer shows another session's indicator against a branch. It matched on the worktree directory alone, so a `ctrl-t` session sharing that directory shadowed the branch's own state
- `--clean` now classifies merged worktrees correctly. `git branch --merged` marks a branch that is checked out in another worktree with `+`, which every wrk worktree branch is by definition, so the whitespace-only prefix the match expected never lined up and nothing was ever pre-selected for removal. Branches are now listed with `--format='%(refname:short)'` and matched exactly, which also stops a `.` in a branch name from acting as a wildcard

## [1.7.1] - 2026-07-18

### Fixed
- Sessions no longer carry a stale SSH agent socket after reattaching from a different SSH connection. `SSH_AUTH_SOCK` is now exported as a stable symlink (`ssh-auth-sock`, alongside `worktrees` under the wrk root) that wrk repoints to the current agent on every invocation, so new sessions and new panes in existing sessions always resolve to the live agent. Pre-existing sessions still carry their original socket path and need to be recreated once to pick this up

## [1.7.0] - 2026-06-28

### Added
- PKM vault sessions. Flag a non-git directory as a vault with a marker file (default `.wrk-vault`) and point `WRK_VAULT_ROOTS` at the vault or a folder of vaults; vaults appear in the picker tagged with 📓 and open a plain session (no worktree, branch, or `WRK_PORT`). Marker filename is configurable via `WRK_VAULT_MARKER`

## [1.6.3] - 2026-06-09

### Fixed
- Selecting `[default]` in the sub-picker now creates a fresh default session instead of attaching to an existing labeled session for the same project. tmux's target syntax falls back to prefix matching, so `wrk-foo` was resolving to an existing `wrk-foo__bar`; targets are now anchored with `=` for exact-name matching

## [1.6.2] - 2026-06-06

### Fixed
- Default session is now matched correctly in the multi-session picker. The previous regex was anchored to end-of-line and didn't account for the trailing tab/attached-count field, so the bare `$BASE` session never appeared in `_sess_info` — leaving `[default]` without its ◆/◇ indicator and underlying the named-session-not-viewable issue addressed cosmetically in v1.6.1
- `[default]` is now always emitted as the first entry in the sub-picker with its real indicator, and the default session is no longer duplicated under its raw `wrk-…` name

## [1.6.1] - 2026-06-06

### Fixed
- Session picker now appears when a project has only named (non-worktree) sessions and no default session; previously the default session was opened unconditionally, hiding the named ones
- Projects with only labeled sessions now include a `[default]` option in the session picker, making the unlabeled base session reachable without exiting the picker

## [1.6.0] - 2026-06-05

### Added

- Set `allow-passthrough on` on all new tmux sessions so cmux notification rings and tab badges work out of the box when running Claude Code or other OSC-aware agents inside `wrk` sessions.
  Degrades gracefully on tmux < 3.3.

## [1.5.4] - 2026-05-28

### Fixed
- New worktree sessions open in the worktree directory on first creation; `git worktree add` stdout was being captured by the command substitution that resolves the session directory, producing an invalid path and causing tmux to fall back to the working directory where `wrk` was invoked

## [1.5.3] - 2026-05-18

### Performance
- Project picker startup drops from ~6s to ~0.1s on a 65-repo machine by replacing `tr`/`sed`/`grep`/`dirname`/`basename` pipelines with bash built-in parameter expansion and an in-process array walk (~650 fewer subprocess forks)

## [1.5.2] - 2026-05-17

### Fixed
- `--clean` now fetches the base branch from origin before checking merge status, preventing false positives when local refs are stale
- Branch picker (`ctrl-o`) prunes deleted remote branches before listing, keeping stale entries out of the picker

### Changed
- Release workflow supports manual trigger (`workflow_dispatch`) for re-running or testing without a new tag push

## [1.5.1] - 2026-05-16

### Fixed
- `ctrl-x` with no active sessions now shows a status-bar message and returns to the project picker instead of silently exiting

## [1.5.0] - 2026-05-16

### Added
- Session indicators throughout all pickers and `--list`: ◆ = attached, ◇ = detached, blank = no session
- Project picker shows ◆/◇ per project based on live tmux sessions
- Branch picker (ctrl-o) shows ◆/◇ per branch based on existing worktree sessions
- Within-project session picker shows ◆/◇ per session
- `--list` STATUS column uses ◆/◇ instead of `active`/`—`; single upfront `tmux list-sessions` call replaces per-worktree `has-session` loop
- `--clean` pickers show ◆/◇ so attached sessions are visible before confirming removal
- `ctrl-x` hotkey in the project picker opens a picker of all live wrk sessions with ◆/◇ indicators and directory tree preview

## [1.4.0] - 2026-05-15

### Added
- `ctrl-t` hotkey in the project picker opens a named session for the highlighted project in its main directory — no worktree created; useful for long-running processes like dev servers
- Multi-session picker splits `[new]` into `[new session]` (same directory, no worktree) and `[new worktree]` (existing branch/worktree behavior)
- `--help` and README document the `ctrl-t` hotkey

## [1.3.2] - 2026-05-08

### Fixed
- fzf pickers no longer error when `FZF_DEFAULT_OPTS` sets a `bat` preview; project and worktree pickers now show a `tree` directory preview instead

### Added
- `tree` is now a required dependency

## [1.3.1] - 2026-05-05

### Fixed
- `mise trust` now runs when opening a main project directory, not only when creating worktrees

## [1.3.0] - 2026-04-30

### Added
- `ctrl-o` hotkey in the project picker opens a branch picker for the highlighted project, creating a worktree-backed session without typing the full project path
- Branch picker lists all local and remote branches (deduplicated); choose `[new]` to type a name and create a fresh branch and worktree in one step
- Project picker now shows a header hint (`enter: open  |  ctrl-o: open branch as worktree`) for discoverability
- `--help` documents the `ctrl-o` hotkey and the `--clean` branch/session side-effects
- README documents `mise` as an optional dependency, `WRK_PORT` assignment and `.env` inheritance, and the full `--clean` workflow

## [1.2.1] - 2026-04-29

### Added
- `--version` flag reports the current version

## [1.2.0] - 2026-04-29

### Added
- Git worktree management for labeled sessions: each label gets an isolated checkout in `WRK_WORKTREE_ROOT` (default: `~/.wrk/worktrees`)
- Branch resolution order: existing local branch → existing remote branch (after `git fetch`) → new branch from HEAD
- `WRK_WORKTREE_ROOT` environment variable to configure worktree storage location
- `--list` subcommand: tabular view of all worktrees with branch, port, and tmux session status
- `--clean` subcommand: fzf-based review and removal of worktrees; merged branches pre-selected, unmerged offered in a second pass; prunes stale git worktree metadata before presenting
- `--help` subcommand
- `WRK_PORT` assignment: each new worktree receives a unique, non-conflicting port written to its `.env`
- `.env` copied from parent repo into each new worktree (with `WRK_PORT` stripped so a fresh value is always assigned)
- `mise trust` run on new worktrees so mise loads the worktree `.env` automatically; warns if mise is not installed

### Changed
- Branch names now preserve hyphens; only tmux session suffixes are restricted to alphanumerics and underscores
- `set -euo pipefail` for stricter error handling

## [1.1.0] - 2026-04-28

### Added
- Multi-session support: pass a session label as a second argument (`wrk [filter] [session-name]`)
- Auto session picker via a second fzf when a project has two or more active sessions
- Works correctly from inside an existing tmux session (`switch-client` instead of `attach`)
- README with usage instructions and configuration reference

## [1.0.0] - 2026-04-06

### Added
- Initial release: fuzzy project picker backed by fzf, one tmux session per git repo

[Unreleased]: https://github.com/danhorst/wrk/compare/v2.7.0...HEAD
[2.7.0]: https://github.com/danhorst/wrk/compare/v2.6.0...v2.7.0
[2.6.0]: https://github.com/danhorst/wrk/compare/v2.5.1...v2.6.0
[2.5.1]: https://github.com/danhorst/wrk/compare/2.5.0...2.5.1
[2.5.0]: https://github.com/danhorst/wrk/compare/2.4.0...2.5.0
[2.4.0]: https://github.com/danhorst/wrk/compare/2.3.0...2.4.0
[2.3.0]: https://github.com/danhorst/wrk/compare/2.2.0...2.3.0
[2.2.0]: https://github.com/danhorst/wrk/compare/2.1.1...2.2.0
[2.1.1]: https://github.com/danhorst/wrk/compare/2.1.0...2.1.1
[2.1.0]: https://github.com/danhorst/wrk/compare/2.0.0...2.1.0
[2.0.0]: https://github.com/danhorst/wrk/compare/1.7.1...2.0.0
[1.7.1]: https://github.com/danhorst/wrk/compare/1.7.0...1.7.1
[1.7.0]: https://github.com/danhorst/wrk/compare/1.6.3...1.7.0
[1.6.3]: https://github.com/danhorst/wrk/compare/1.6.2...1.6.3
[1.6.2]: https://github.com/danhorst/wrk/compare/1.6.1...1.6.2
[1.6.1]: https://github.com/danhorst/wrk/compare/1.6.0...1.6.1
[1.6.0]: https://github.com/danhorst/wrk/compare/1.5.4...1.6.0
[1.5.4]: https://github.com/danhorst/wrk/compare/1.5.3...1.5.4
[1.5.3]: https://github.com/danhorst/wrk/compare/1.5.2...1.5.3
[1.5.2]: https://github.com/danhorst/wrk/compare/1.5.1...1.5.2
[1.5.1]: https://github.com/danhorst/wrk/compare/v1.5.0...v1.5.1
[1.5.0]: https://github.com/danhorst/wrk/compare/1.4.0...1.5.0
[1.4.0]: https://github.com/danhorst/wrk/compare/1.3.2...1.4.0
[1.3.2]: https://github.com/danhorst/wrk/compare/1.3.1...1.3.2
[1.3.1]: https://github.com/danhorst/wrk/compare/1.3.0...1.3.1
[1.3.0]: https://github.com/danhorst/wrk/compare/1.2.1...1.3.0
[1.2.1]: https://github.com/danhorst/wrk/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/danhorst/wrk/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/danhorst/wrk/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/danhorst/wrk/releases/tag/v1.0.0
