# wrk

Build with `make build`. The Go entrypoint in `cmd/wrk` dispatches headless commands before interactive setup.
Keep Git identity, locks and cleanup validation in `internal/workspace`, session workflows in `internal/interactive`,
and graph and installation logic in `internal/beads` and `internal/skill`.
The embedded workflow and the Homebrew copy share `skills/wrk-workspaces/SKILL.md`.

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

Run `make build` after edits or branch changes. The symlink follows the rebuilt binary.
Turn the shadow off before upgrading via Homebrew.
Development builds stamp the Git revision and dirty state during compilation.
The tap sets `main.version` and `main.skillRoot` at link time for release builds.

## Tests

Run `make test` for Go tests, vet, Bats cleanup tests and the workspace suite.
Run `make integration` to include the disposable graph suite with Homebrew Beads and Dolt.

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

The script promotes the changelog, updates VERSION, commits, tags and pushes. The release workflow calculates the source checksum and updates the tap.

Before running: populate `## [Unreleased]` in CHANGELOG.md with the release notes.

The release commit contains only `VERSION` and `CHANGELOG.md` — commit README or any other changes separately before running the script.
