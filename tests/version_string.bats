load 'test_helper'

# version_string keys off $0, so it's exercised by actually running `wrk
# --version` as a subprocess rather than by sourcing and calling the function
# directly (which would see bats' own $0, not a copy under test).

setup() {
  TEST_TMP="$(mktemp -d)"
}

teardown() {
  rm -rf "$TEST_TMP"
}

@test "an untracked copy reports the bare version" {
  cp "$WRK_SCRIPT" "$TEST_TMP/wrk"
  chmod +x "$TEST_TMP/wrk"

  run "$TEST_TMP/wrk" --version
  [ "$status" -eq 0 ]
  [[ "$output" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+$ ]]
}

@test "a clean git-tracked checkout reports +dev.<sha>" {
  cp "$WRK_SCRIPT" "$TEST_TMP/wrk"
  chmod +x "$TEST_TMP/wrk"
  git -C "$TEST_TMP" init --quiet
  git -C "$TEST_TMP" config user.email test@example.com
  git -C "$TEST_TMP" config user.name Test
  git -C "$TEST_TMP" add wrk
  git -C "$TEST_TMP" commit --quiet -m init

  run "$TEST_TMP/wrk" --version
  [ "$status" -eq 0 ]
  [[ "$output" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+\+dev\.[0-9a-f]+$ ]]
}

@test "a dirty checkout appends .dirty" {
  cp "$WRK_SCRIPT" "$TEST_TMP/wrk"
  chmod +x "$TEST_TMP/wrk"
  git -C "$TEST_TMP" init --quiet
  git -C "$TEST_TMP" config user.email test@example.com
  git -C "$TEST_TMP" config user.name Test
  git -C "$TEST_TMP" add wrk
  git -C "$TEST_TMP" commit --quiet -m init
  printf '\n# a local edit\n' >> "$TEST_TMP/wrk"

  run "$TEST_TMP/wrk" --version
  [ "$status" -eq 0 ]
  [[ "$output" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+\+dev\.[0-9a-f]+\.dirty$ ]]
}

@test "an untracked copy dropped into an unrelated repo still reports bare" {
  mkdir -p "$TEST_TMP/other-repo"
  git -C "$TEST_TMP/other-repo" init --quiet
  cp "$WRK_SCRIPT" "$TEST_TMP/other-repo/wrk"
  chmod +x "$TEST_TMP/other-repo/wrk"

  run "$TEST_TMP/other-repo/wrk" --version
  [ "$status" -eq 0 ]
  [[ "$output" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+$ ]]
}

@test "following a symlink into a checkout reports that checkout's +dev.<sha>" {
  mkdir -p "$TEST_TMP/checkout" "$TEST_TMP/bin"
  cp "$WRK_SCRIPT" "$TEST_TMP/checkout/wrk"
  chmod +x "$TEST_TMP/checkout/wrk"
  git -C "$TEST_TMP/checkout" init --quiet
  git -C "$TEST_TMP/checkout" config user.email test@example.com
  git -C "$TEST_TMP/checkout" config user.name Test
  git -C "$TEST_TMP/checkout" add wrk
  git -C "$TEST_TMP/checkout" commit --quiet -m init
  ln -s "$TEST_TMP/checkout/wrk" "$TEST_TMP/bin/wrk"

  run "$TEST_TMP/bin/wrk" --version
  [ "$status" -eq 0 ]
  [[ "$output" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+\+dev\.[0-9a-f]+$ ]]
}
