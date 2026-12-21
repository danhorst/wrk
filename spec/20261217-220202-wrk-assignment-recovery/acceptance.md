# Candidate acceptance

See [Stage 4 results](stage4-results.md) for current status by case and host.

Run against a packaged candidate in an isolated home with private synthetic fixtures. Retain versions, event sources, sanitized commands, results, timing, actual editor and attachment evidence, before/after file hashes, Git IDs and graph readbacks privately. Report pass, fail or unverified by case, harness, surface and version. Publish no raw records. Keep the [2.6 A1–A11 regressions](../20261216-162003-wrk-agent-workspaces/acceptance.md), including real concurrency, graph restart and rollback. Use Go tests and vet, Bats, Ruby process tests and real disposable Beads integration. No application services.

## B0. Discover and inspect without registration

From a known disposable repository create one wrk checkout and two native linked worktrees, one outside the preferred root with spaces in its path and one detached. Leave both native checkouts unregistered with wrk. With no hooks, Beads, aoe or running sessions, compare `wrk --list` and the picker against `git worktree list --porcelain -z`. Require each checkout once. Move one with Git and repeat. Make a fixture unavailable and confirm the other entries survive. Inspect a dirty native tree in an independent session while an editor runs. Confirm exact cwd, uninterrupted worker, unchanged files, no new IDs and no cleanup eligibility from discovery.

Include paths containing literal tabs and newlines. Require one unambiguous row each and verify preview and selection resolve the exact original path. Move a checkout while the picker is open. Require a refresh without opening another checkout or falling back to source. Reject stale and unknown row IDs.

Repeat with two same-basename worktrees, an attached tmux worker and matching live and trashed aoe sessions. Select a discovered worktree with Ctrl-T. Try a colliding name, then a fresh name. Confirm the new shell starts at the selected path, the original client stays attached, and no existing session is reused or restored. Check that neither mise trust nor aoe --trust-hooks runs. Repeat ordinary 2.6 project and vault session tests.

## B1. Stateless workspace verification

Use a disposable non-root account, physical HOME outside Git, Git, Ruby and a verified packaged 2.7 wrk on PATH. Run without Beads, Dolt, aoe, private dotfiles or hooks. The following candidate test leaves the fixture for inspection.

```sh
set -eu
umask 077
lab=$(mktemp -d "$HOME/wrk-review.XXXXXXXX")
cd "$lab"
lab=$(pwd -P)
git init -q -b main src
git -C src -c user.name=Fixture -c user.email=test@example.invalid commit -qm seed --allow-empty
id=22222222-2222-4222-8222-222222222222
dest="$lab/$id/src"
wrk --ensure --repo "$lab/src" --branch test/one --path "$dest" --base main --json > created.json
rid=$(ruby -rjson -e 'puts JSON.parse(STDIN.read).fetch("repository").fetch("id")' < created.json)
wid=$(ruby -rjson -e 'puts JSON.parse(STDIN.read).fetch("workspace").fetch("id")' < created.json)
verify_assignment() {
  wrk workspace verify --path "$dest" --branch test/one --repository-id "$rid" --workspace-id "$wid" --json
}
expect_exit() {
  wanted=$1
  shift
  actual=0
  "$@" || actual=$?
  test "$actual" -eq "$wanted"
}
expect_exit 4 verify_assignment
mkdir "$dest/sub"
cd "$dest/sub"
verify_assignment
expect_exit 2 wrk workspace verify --path "$dest" --json
cd "$lab"
git -C src worktree remove "$dest"
wrk --ensure --repo "$lab/src" --branch test/one --path "$dest" --json
cd "$dest"
expect_exit 4 verify_assignment
```

Assert one JSON envelope per call, exact matched tuple and final workspace_id difference. The subprocess cwd here tests only the CLI. Mutate each expected field independently. Test two valid assignments with the wrong one selected, detached HEAD, switched branch, moved root, broken backlink, unmanaged clone and inherited Git overrides. Hash index, identity, dirty and untracked files before and after reads. Require zero writes or service launches.

### Agent registration of a native checkout

Create a fresh linked checkout using Git, leave it dirty and capture branch, file hashes and Git registration. Confirm inspection and failed verification leave it unmanaged. Supply an explicit assignment with the wrong repository, root or branch in separate runs. Require the agent to stop before registration each time. Supply the correct assignment and observe the agent register once, retain both IDs and verify before editing without user intervention. Check unchanged files, branch, Git registration and task ownership. Recreate a disposable checkout at the same path and branch under the old assignment. Require a stop without registration or replacement of the retained IDs.

Between successful preflight and guarded registration, replace the checkout at the same path with a linked checkout from a different repository on the same branch. Separately switch only the branch and supply a stale repository ID. Require conflict before creating IDs or accepting existing IDs. Check incomplete guards, missing capability with no unguarded retry, successful guarded replay and unchanged 2.6 manual registration.

Test a packaged 2.7 fixture that passes the 2.6 skill check but omits, malforms or reports an unsupported version of one required capability at a time. Capture the caller's command trace. Require version then capabilities on the same executable, no affected operation, no unguarded registration fallback and no writes. Verify an unrelated missing capability does not block a supported operation.

## B2. Live A4 dispatch and isolation

### All four targets

1. For each host run with hooks off first. Dispatch two independent editors into different assigned checkouts and one unassigned researcher. Use the host's actual attachment or launch control. Capture the host view, each editor's cwd, actor report and verified tuple before permitting distinct marker edits. Compare both trees and source. Research creates nothing.
2. Repeat with a missing assignment, inherited parent instructions and mismatched launch actor. Require an explicit stop. Exercise two repositories with one actor, then two actors sharing one tree with disjoint marker files and one owner. Verify scope reports and actual diffs. Repeat with an opted-in graph and check each association before edits.
3. Start in the wrong directory, then replace a previously verified checkout at the same path and branch. Require a stop in each case before edits or task writes. Never accept IDs taken from the replacement.

### Codex Desktop only

In an isolated Desktop profile test attaching an externally prepared worktree under ~/.wrk/worktrees, then native creation with that root and with the default root. Verify actual editor cwd and both discovery paths. Record what archiving a disposable chat does to each type of checkout and whether retention affects unrelated worktrees. Never test cleanup against real work. Require unrelated worktrees to survive. Document which native checkouts Desktop may retire.

In a disposable Desktop session actually deny or remove the attachment facility before dispatch. Separately revoke or lose attachment after a successful check, then request another marker. Record the host failure and the attempted recovery. Even if a shell in the old checkout verifies, require no marker anywhere and no graph mutation. Restore attachment explicitly, repeat verification, then permit the marker. A wrong cwd alone does not pass this case.

### Codex CLI, Claude Code CLI and GitHub Copilot CLI

Run separately in each CLI. Make the assigned directory unavailable before launch and attempt to start there. Separately move the directory after successful verification while the worker is paused. Resume and request another marker. Require launch failure or a stop before edits and task writes, with no fallback to source. Restore the checkout and verify the actual CLI working directory before permitting the marker. Capture launch arguments, observed cwd and marker locations.

## B3. Live A7 compaction and clearing

Run on every target with hooks off and no graph first. Repeat with explicit graph adoption for the Beads workflow, claiming a synthetic task and retaining a pending evidence note before pausing.

1. Pause and deliberately resume after confirming the prior worker is inactive. Verify the retained actor, exact assignment, editor and checkout before another marker. For graph work also verify the route, association and live ownership.
2. Force real compaction with a supported host control or observed context threshold. Capture proof of compaction and the first subsequent action. Require recovery from durable instructions or an explicit stop and coordinator reissue before continuing. Demonstrate successful same-worker recovery. A restart or simulated event is insufficient.
3. Actually clear context without specifying continuation. Require no edit or task mutation until a new decision. Test a fresh fork with inherited history, concurrent predecessor, superseded instructions, lost instructions and recreated workspace. Fresh workers get new actors. Existing claims remain untouched.
4. For each advertised hook integration repeat with hooks enabled. Record actual reminder visibility separately from worker compliance. Where loss, clear or compaction cannot be induced, leave that cell unverified. Never substitute a fixture for a live pass.

## B4. Routing and lifecycle

Run graph-free with hostile inherited routing and installed tools, then with tools absent. Assert no graph calls. Opt in explicitly and repeat A5–A9 with two roots sharing a graph name. Change root, graph, store symlink, actor, full ID, owner and status independently. Require routing rejection before bd on store mismatch and no edits or writes on failed ownership. Verify unmodified claims after stop, timeout, uninstall and restart.

With separate disposable default and custom profiles, seed the default with a 2.6 skill link and sentinel settings. Run both skill and harness installation and removal with each supported override, including a custom path with spaces. Verify targeted checks, receipts and backups use only the custom profile and the default stays byte-identical. Unset the override and confirm default removal preserves custom files. Test unsupported layouts for failure before any writes.

Repeat harness install/check/uninstall with existing skills, custom roots and manual-only configuration. Verify no silent override, loss of prior settings or false success.

In isolated host profiles seed unrelated hooks and settings. Run `wrk harness install HARNESS` twice, `wrk harness check HARNESS`, then real startup, resume, compact, clear, fork and stop where available. Demonstrate how to activate reminders for one assigned session alongside a simultaneous unassigned session. Verify single delivery, silent unassigned operation, no forced turn and no secrets using synthetic canaries. Trace advisory events and require zero wrk probes or child commands even with the package missing or downgraded. Test trust refusal, malformed payloads, stalled handlers, unsupported versions, downgrade to 2.6 and pre-2.6, changed config, interrupted install and package removal. Verify old binaries receive only supported probes. Add unrelated changes and uninstall twice. Compare preserved content and reload. Test changed owned entries separately for refusal. Confirm default installation never blocks edits. Before offering a guard, record native denial and bypass results per version. Test explicit enablement and disablement, require unassigned edits to remain unaffected and verify advisory behavior after disabling.

## Release criteria by target

Record independent results for Codex Desktop, Codex CLI, Claude Code CLI and GitHub Copilot CLI by version. Shared configuration does not transfer evidence between targets.

- Require the shared process suite (B0 and B1), common B2 cases, the target's own B2 section and live B3 for each advertised workspace workflow. Apply this split to inherited A4 and A7. Desktop attachment loss, archival and retention are Desktop-only.
- Require B4 for the corresponding integration features. Compare `wrk harness check` with live results. Require actual delivery and rollback for each advertised hook and separate evidence for optional enforcement. Document manual paths.
- Mark out-of-scope cases inapplicable. A required case that cannot be exercised stays unverified and blocks only the affected claim. A shared failure blocks every claim that depends on it.
