# Migrate wrk to Go before 2.6.0

## Outcome

Replace the installed Bash dispatcher and Ruby helpers with one Go executable for macOS and Linux. Use c638711 as the behavioral reference. The agent workspace spec continues to govern the protocol and ownership boundaries. This document supersedes its language, interpreter and packaging choices. No existing checkout, registration, metadata, graph or user configuration needs migration.

## Compatibility contract

- Keep commands, argument ordering, environment overrides, standard streams, status codes, help and release version output. Development builds report the base version and available Git revision and dirty state at build time.
- Dispatch machine commands before session discovery. Preserve schemas, error codes and JSON-only failures. Reads stay local and leave repositories unchanged. Validate exact repository identity, refs, paths and metadata. Serialize mutations across processes and retain the lock through child Git operations. Repeat ensure must reuse the original checkout. Recheck cleanup identity and cleanliness after confirmation.
- Preserve project discovery, display rows, fzf actions, session naming, tmux and aoe lifecycle, SSH agent forwarding and interactive worktree creation and cleanup. Pass paths and user arguments separately to external commands.
- Keep Beads explicitly routed and isolated. Preserve actor attribution, inherited routing refusal, store validation, export and error propagation. Keep Git, fzf, tmux, aoe, bd and Dolt external. No new daemon, database, Git library or terminal UI.
- Embed help and the portable skill. Keep explicit skill installation, bounded compatibility checks and ownership-safe link removal. Homebrew provides a stable opt path. Personal opt-in, tool installation and workstation policy remain in work-dotfiles. Package installation must leave user homes untouched.

## Delivery

Use cmd/wrk for dispatch and internal packages for workspace operations, interactive workflows, Beads and skill management. Build with Go and inject release version at link time. Keep the existing tap pin installable until the release workflow advances it. Remove the old runtime once parity passes. Roll back by rebuilding the reference with its matching tap (32e3224) and workstation integration (1a07eeb).

## Acceptance

Run Go tests and vet, port shell function tests to Go or process tests, compare representative public output with the reference and run the existing real Git and isolated Beads suites against the binary. Exercise concurrent creation, interrupted mutation, cleanup races, bad metadata, routing conflicts and skill ownership. Stage a candidate Homebrew install under a temporary prefix and verify the workstation adapters. Record any untested interactive or host-specific behavior. Publishing a release is separate.

## Implementation decisions

The development binary is an ignored build output at `./wrk`. Rebuild after editing or changing branches. Release builds use `-X main.version=VERSION` with the actual release number. The tap also injects `main.skillRoot` and installs the canonical skill file there. Standalone release binaries materialize the embedded file on explicit install and refuse to overwrite changed or unrecognized content. Uninstall leaves that source in place and removes only the matching harness link.

Go decodes aoe JSON directly, so auto detection now needs only aoe. The sole additional Go module is golang.org/x/text for Unicode case folding and normalization of path aliases. Go uses native advisory locks. The private cleanup helper interface is now a direct package call. The two Ruby process suites remain independent checks of the public CLI.

See [verification results](results.md).
