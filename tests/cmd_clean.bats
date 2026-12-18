bats_require_minimum_version 1.5.0

WRK_SCRIPT="${WRK_BIN:-$BATS_TEST_DIRNAME/../wrk}"

cmd_clean() {
  WRK_PROJECT_ROOT="$PROJECT_ROOT" WRK_WORKTREE_ROOT="$WORKTREE_ROOT" WRK_BACKEND=tmux "$WRK_SCRIPT" --clean
}

# cmd_clean's merged/unmerged classification once had a real bug (a worktree
# branch is always shown with a `+` marker by plain `git branch`, which meant
# nothing was ever classified as merged). fzf is stubbed out here so these
# tests exercise classification and confirmation against real Git worktrees.
# The stub records the picker rows and selects merged candidates on request.

setup() {
  TEST_TMP="$(cd "$(mktemp -d)" && pwd -P)"
  PROJECT_ROOT="$TEST_TMP/projects"
  WORKTREE_ROOT="$TEST_TMP/work trees"
  mkdir -p "$PROJECT_ROOT/org" "$WORKTREE_ROOT/org/repo"

  local origin="$TEST_TMP/origin.git"
  SOURCE_REPO="$PROJECT_ROOT/org/repo"
  local source="$SOURCE_REPO"
  git init --quiet --bare "$origin"
  git clone --quiet "$origin" "$source"
  git -C "$source" config user.email test@example.com
  git -C "$source" config user.name Test
  git -C "$source" checkout --quiet -b main
  git -C "$source" commit --quiet --allow-empty -m init
  git -C "$source" push --quiet origin main

  git -C "$source" branch merged-branch main
  git -C "$source" worktree add --quiet "$WORKTREE_ROOT/org/repo/merged-branch" merged-branch

  git -C "$source" branch unmerged-branch main
  git -C "$source" worktree add --quiet "$WORKTREE_ROOT/org/repo/unmerged-branch" unmerged-branch
  git -C "$WORKTREE_ROOT/org/repo/unmerged-branch" commit --quiet --allow-empty -m "not merged"

  mkdir -p "$TEST_TMP/bin"
  cat > "$TEST_TMP/bin/fzf" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
data="$(cat)"
case "$*" in
  *"Remove merged worktrees?"*)
    printf '%s' "$data" > "$FZF_CAPTURE_DIR/merged"
    if [ -n "${FZF_REGISTER:-}" ]; then
      "$FZF_WRK" --register --repo "$FZF_REGISTER" --json > "$FZF_CAPTURE_DIR/registered.json"
    fi
    if [ "${FZF_CONFIRM_MERGED:-}" = 1 ]; then
      printf '%s\n' "$data"
      exit 0
    fi
    ;;
  *"Also remove unmerged worktrees?"*) printf '%s' "$data" > "$FZF_CAPTURE_DIR/unmerged" ;;
esac
exit 1
STUB
  chmod +x "$TEST_TMP/bin/fzf"
  export FZF_CAPTURE_DIR="$TEST_TMP"
  export FZF_WRK="$WRK_SCRIPT"
  export PATH="$TEST_TMP/bin:$PATH"

  export SOURCE_REPO WORKTREE_ROOT TEST_TMP
  cat > "$TEST_TMP/bin/tmux" <<'STUB'
#!/usr/bin/env bash
set -eu
[[ "$*" == 'kill-session -t =wrk-repo__merged_branch' ]] || exit 1
target="$WORKTREE_ROOT/org/repo/merged-branch"
[ ! -e "$target" ] || exit 1
! git -C "$SOURCE_REPO" show-ref --verify --quiet refs/heads/merged-branch || exit 1
printf '%s\n' "$target" >> "$TEST_TMP/purged"
STUB
  chmod +x "$TEST_TMP/bin/tmux"
}

teardown() {
  rm -rf "$TEST_TMP"
}

@test "cmd_clean classifies a branch merged into origin/main as merged" {
  cmd_clean

  [ -f "$TEST_TMP/merged" ]
  grep -qF $'org/repo/merged-branch\t' "$TEST_TMP/merged"
  run ! grep -qF 'org/repo/unmerged-branch' "$TEST_TMP/merged"
}

@test "cmd_clean classifies a branch with unmerged commits as unmerged" {
  cmd_clean

  [ -f "$TEST_TMP/unmerged" ]
  grep -qF $'org/repo/unmerged-branch\t' "$TEST_TMP/unmerged"
  run ! grep -qF 'org/repo/merged-branch' "$TEST_TMP/unmerged"
}

@test "cmd_clean reports no worktrees when none exist" {
  rm -rf "$WORKTREE_ROOT"
  mkdir -p "$WORKTREE_ROOT"

  run cmd_clean
  [ "$status" -eq 0 ]
  [ "$output" = 'No worktrees found.' ]
}

@test "cmd_clean preserves dirty, managed, locked, and newly registered worktrees" {
  local legacy="$WORKTREE_ROOT/org/repo"
  local branch
  for branch in dirty managed locked registering; do
    git -C "$SOURCE_REPO" worktree add --quiet -b "$branch" "$legacy/$branch" main
  done
  printf 'local work\n' > "$legacy/dirty/local.txt"
  git -C "$SOURCE_REPO" worktree lock "$legacy/locked"
  "$WRK_SCRIPT" --register --repo "$legacy/managed" --json
  export FZF_CONFIRM_MERGED=1 FZF_REGISTER="$legacy/registering"

  run cmd_clean
  [ "$status" -eq 0 ]
  [[ "$output" == *'Removed: org/repo/merged-branch'* ]]
  [[ "$output" == *"$legacy/dirty"* ]]
  [[ "$output" == *"$legacy/registering"* ]]

  grep -qF $'org/repo/registering\t' "$TEST_TMP/merged"
  grep -qF $'org/repo/dirty\t' "$TEST_TMP/merged"
  run ! grep -Eq 'org/repo/(managed|locked)' "$TEST_TMP/merged"
  [ "$(cat "$legacy/dirty/local.txt")" = 'local work' ]
  for branch in dirty managed locked registering unmerged-branch; do
    [ -f "$legacy/$branch/.git" ]
    git -C "$SOURCE_REPO" show-ref --verify --quiet "refs/heads/$branch"
  done
  [ ! -e "$legacy/merged-branch" ]
  run ! git -C "$SOURCE_REPO" show-ref --verify --quiet refs/heads/merged-branch
  [ "$(cat "$TEST_TMP/purged")" = "$legacy/merged-branch" ]
}

@test "cmd_clean preserves prunable managed worktree administration" {
  local missing="$TEST_TMP/outside-legacy-root"
  git -C "$SOURCE_REPO" worktree add --quiet -b missing "$missing" main
  "$WRK_SCRIPT" --register --repo "$missing" --json
  local admin
  admin=$(git -C "$missing" rev-parse --absolute-git-dir)
  rm -rf "$missing"
  touch -t 200001010000 "$admin/gitdir"
  run git -C "$SOURCE_REPO" worktree prune --dry-run --verbose
  [ "$status" -eq 0 ]
  [[ "$output" == *"${admin##*/}"* ]]

  export FZF_CONFIRM_MERGED=1
  cmd_clean

  [ -f "$admin/gitdir" ]
  [ -f "$admin/wrk/workspace.json" ]
  [ "$(cat "$TEST_TMP/purged")" = "$WORKTREE_ROOT/org/repo/merged-branch" ]
}

@test "cmd_clean does not offer legacy-shaped paths under a UUIDv4 root" {
  local assignment='090e000b-0db1-4602-9783-077a26233bb5'
  local branch='interrupted'
  local source="$PROJECT_ROOT/$assignment/repo"
  local wt="$WORKTREE_ROOT/$assignment/repo/$branch"
  mkdir -p "$PROJECT_ROOT/$assignment" "$WORKTREE_ROOT/$assignment/repo"
  git clone --quiet --branch main "$TEST_TMP/origin.git" "$source"
  git -C "$source" worktree add --quiet -b "$branch" "$wt" main
  export FZF_CONFIRM_MERGED=1

  cmd_clean

  run ! grep -Fq "$assignment" "$TEST_TMP/merged" "$TEST_TMP/unmerged"
  [ -f "$wt/.git" ]
  git -C "$source" show-ref --verify --quiet "refs/heads/$branch"
  [ "$(cat "$TEST_TMP/purged")" = "$WORKTREE_ROOT/org/repo/merged-branch" ]
}
