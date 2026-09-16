load 'test_helper'

setup() {
  load_wrk
}

@test "branch_name replaces slashes with hyphens" {
  run branch_name "feature/foo"
  [ "$output" = "feature-foo" ]
}

@test "branch_name collapses other unsafe characters to hyphens" {
  run branch_name "feature foo!bar"
  [ "$output" = "feature-foo-bar" ]
}

@test "branch_name passes safe characters through unchanged" {
  run branch_name "feature.foo_bar-1"
  [ "$output" = "feature.foo_bar-1" ]
}

@test "session_label converts hyphens and dots to underscores" {
  run session_label "feature-foo.bar"
  [ "$output" = "feature_foo_bar" ]
}

@test "session_label passes alphanumerics through unchanged" {
  run session_label "feature123"
  [ "$output" = "feature123" ]
}

@test "canon_dir resolves an existing directory to its physical path" {
  local tmp; tmp="$(mktemp -d)"
  run canon_dir "$tmp"
  [ "$status" -eq 0 ]
  [ "$output" = "$(cd "$tmp" && pwd -P)" ]
  rmdir "$tmp"
}

@test "canon_dir passes a nonexistent path through with trailing slash stripped" {
  run canon_dir "/no/such/path/"
  [ "$output" = "/no/such/path" ]
}
