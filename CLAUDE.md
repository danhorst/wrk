# wrk

The Bash entrypoint (`wrk`) manages interactive sessions for Git repositories.
`libexec/wrk_workspaces.rb` implements the headless JSON commands and guards legacy cleanup with the same repository lock.
Keep the portable agent workflow in `skills/wrk-workspaces/SKILL.md` and the optional Beads and skill commands in `libexec/wrk_beads.rb` and `libexec/wrk_skill.rb`.

## Testing an unreleased build

```sh
./scripts/pre-release on      # `wrk` resolves to this working tree
./scripts/pre-release off     # back to the Homebrew build
./scripts/pre-release status  # which build is live
./scripts/pre-release         # toggle
```

Symlinks the repo copy into `~/.local/bin` (override with `WRK_SHADOW_DIR`) and
unlinks the Homebrew keg when its bin precedes that directory on PATH. The keg
stays installed, so `off` restores it with `brew link`.

The symlink points at the file, so edits are live — and a `git checkout` here
changes `wrk` system-wide until it's switched off. Turn it off before `brew
upgrade wrk`, or the upgrade won't take effect.

`wrk --version` says which build it is: an installed one prints a bare `2.1.1`,
a checkout prints `2.1.1+dev.<sha>`, and `.dirty` is appended when `wrk` itself
has uncommitted edits. `pre-release status` reports the same string.

## Unit tests

```sh
mise exec -- bats tests/   # or `bats tests/` if bats is already on PATH
ruby tests/beads_integration.rb  # Disposable graph, requires Homebrew Beads and Dolt
ruby tests/workspaces_test.rb
```

`tests/test_helper.bash` sources `wrk` directly; a guard just above the
subcommand dispatch (`if [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then return 0; fi`)
stops the interactive flow from running when the script is sourced instead of
executed. Coverage today: the pure string functions (`branch_name`,
`session_label`, `canon_dir`), the row/glyph helpers (`glyph_rank`,
`rows_project_ind`, `rows_project_sessions`, `rows_worktree_ind`) against
synthetic `$_ROWS` fixtures, `resolve_worktree` and `cmd_clean`'s
classification and removal safeguards against scratch git repos, and `version_string`
by running `wrk --version` as a subprocess against copied/symlinked checkouts
(it keys off `$0`, so it can't be exercised by sourcing). `tmux`/`aoe`-coupled
functions beyond the row helpers, and the interactive pickers themselves,
aren't covered.

The Minitest suite exercises the executable against disposable Git repositories,
including real concurrent preparation, interrupted Git children and the
ten-second lock timeout. It requires Ruby 3.2+ and no running services.
Set `WRK_BIN` to an absolute path to exercise a candidate executable in either Ruby suite.

## Release process

Releases involve two repos: this one (`danhorst/wrk`) and the Homebrew tap
(`danhorst/homebrew-tap`, at `../homebrew-tap`).

Run the release script:
```sh
./scripts/release vX.Y.Z
```

The script handles CHANGELOG promotion, commit, annotated tag, push, SHA256 fetch, and formula update.

Before running: populate `## [Unreleased]` in CHANGELOG.md with the release notes.

The release commit contains only `wrk` and `CHANGELOG.md` — commit README or any other changes separately before running the script.
