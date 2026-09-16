bats_require_minimum_version 1.5.0

load 'test_helper'

setup() {
  load_wrk

  TEST_TMP="$(mktemp -d)"
  ORIGIN="$TEST_TMP/origin.git"
  PROJECT="$TEST_TMP/project"
  WORKTREE_ROOT="$TEST_TMP/worktrees"

  git init --quiet --bare "$ORIGIN"
  git clone --quiet "$ORIGIN" "$PROJECT"
  git -C "$PROJECT" config user.email test@example.com
  git -C "$PROJECT" config user.name Test
  git -C "$PROJECT" checkout --quiet -b main
  git -C "$PROJECT" commit --quiet --allow-empty -m init
  git -C "$PROJECT" push --quiet origin main
}

teardown() {
  rm -rf "$TEST_TMP"
}

@test "resolve_worktree checks out a new branch under its sanitized directory name" {
  run --separate-stderr resolve_worktree "$PROJECT" "proj" "newbranch"
  [ "$status" -eq 0 ]
  local wt="$output"
  [ "$wt" = "$WORKTREE_ROOT/proj/newbranch" ]
  [ "$(git -C "$wt" branch --show-current)" = "newbranch" ]
}

@test "resolve_worktree checks out an existing local branch" {
  git -C "$PROJECT" branch existingbranch

  run --separate-stderr resolve_worktree "$PROJECT" "proj" "existingbranch"
  [ "$status" -eq 0 ]
  [ "$(git -C "$output" branch --show-current)" = "existingbranch" ]
}

@test "a slash-containing branch name sanitizes the worktree dir but keeps the real branch name" {
  run --separate-stderr resolve_worktree "$PROJECT" "proj" "feature/foo"
  [ "$status" -eq 0 ]
  local wt="$output"

  [ "$wt" = "$WORKTREE_ROOT/proj/feature-foo" ]
  [ "$(git -C "$wt" branch --show-current)" = "feature/foo" ]
}

@test "a slash-containing branch tracks its upstream by the real (unsanitized) name" {
  git -C "$PROJECT" checkout --quiet -b feature/bar
  git -C "$PROJECT" push --quiet origin feature/bar
  git -C "$PROJECT" checkout --quiet main
  git -C "$PROJECT" branch -D feature/bar

  run --separate-stderr resolve_worktree "$PROJECT" "proj" "feature/bar"
  [ "$status" -eq 0 ]
  local wt="$output"

  [ "$wt" = "$WORKTREE_ROOT/proj/feature-bar" ]
  [ "$(git -C "$wt" branch --show-current)" = "feature/bar" ]
  [ "$(git -C "$wt" rev-parse --abbrev-ref 'feature/bar@{upstream}')" = "origin/feature/bar" ]
}
