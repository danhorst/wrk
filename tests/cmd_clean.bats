bats_require_minimum_version 1.5.0

load 'test_helper'

# cmd_clean's merged/unmerged classification once had a real bug (a worktree
# branch is always shown with a `+` marker by plain `git branch`, which meant
# nothing was ever classified as merged). fzf is stubbed out here so these
# tests exercise only that classification, not the interactive picker: the
# stub records which relpaths it was offered under each prompt, then declines
# the selection (exit 1, nothing removed).

setup() {
  load_wrk

  TEST_TMP="$(mktemp -d)"
  PROJECT_ROOT="$TEST_TMP/projects"
  WORKTREE_ROOT="$TEST_TMP/worktrees"
  mkdir -p "$PROJECT_ROOT/org" "$WORKTREE_ROOT/org/repo"

  local origin="$TEST_TMP/origin.git"
  local source="$PROJECT_ROOT/org/repo"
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
data="$(cat)"
case "$*" in
  *"Remove merged worktrees?"*)        printf '%s' "$data" > "$FZF_CAPTURE_DIR/merged" ;;
  *"Also remove unmerged worktrees?"*) printf '%s' "$data" > "$FZF_CAPTURE_DIR/unmerged" ;;
esac
exit 1
STUB
  chmod +x "$TEST_TMP/bin/fzf"
  export FZF_CAPTURE_DIR="$TEST_TMP"
  export PATH="$TEST_TMP/bin:$PATH"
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
