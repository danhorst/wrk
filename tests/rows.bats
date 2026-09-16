load 'test_helper'

setup() {
  load_wrk
}

# Row shape shared by tmux_rows/aoe_rows: key, pkey, branch, label, glyph, path, isdef.
make_row() {
  printf '%s%s%s%s%s%s%s%s%s%s%s%s%s' \
    "$1" "$SEP" "$2" "$SEP" "$3" "$SEP" "$4" "$SEP" "$5" "$SEP" "$6" "$SEP" "$7"
}

@test "glyph_rank orders glyphs from idle to error" {
  glyph_rank '◇'; [ "$GLYPH_RANK" -eq 1 ]
  glyph_rank '◐'; [ "$GLYPH_RANK" -eq 2 ]
  glyph_rank '◆'; [ "$GLYPH_RANK" -eq 3 ]
  glyph_rank '●'; [ "$GLYPH_RANK" -eq 4 ]
  glyph_rank '✖'; [ "$GLYPH_RANK" -eq 5 ]
  glyph_rank 'x'; [ "$GLYPH_RANK" -eq 0 ]
}

@test "rows_project_ind picks the highest-ranked glyph among matching rows" {
  _ROWS="$(printf '%s\n%s\n%s\n' \
    "$(make_row web-a web idle web ◇ /p 0)" \
    "$(make_row web-b web attached web ◆ /p 0)" \
    "$(make_row other-a other idle other ✖ /p 0)")"

  rows_project_ind web
  [ "$IND" = '◆' ]
}

@test "rows_project_ind is blank when nothing matches the project key" {
  _ROWS="$(make_row web-a web idle web ◇ /p 0)"

  rows_project_ind nosuchproject
  [ "$IND" = ' ' ]
}

@test "rows_project_sessions counts matches and captures the first one" {
  _ROWS="$(printf '%s\n%s\n%s\n' \
    "$(make_row web-a web branch-a label-a ◇ /p 0)" \
    "$(make_row web-b web branch-b label-b ◆ /p 0)" \
    "$(make_row other-a other branch-c label-c ◇ /p 0)")"

  rows_project_sessions web
  [ "$PROJ_COUNT" -eq 2 ]
  [ "$PROJ_KEY" = 'web-a' ]
  [ "$PROJ_LABEL" = 'label-a' ]
}

@test "rows_project_sessions reports zero for a project with no sessions" {
  _ROWS="$(make_row web-a web branch-a label-a ◇ /p 0)"

  rows_project_sessions nosuchproject
  [ "$PROJ_COUNT" -eq 0 ]
  [ "$PROJ_KEY" = '' ]
  [ "$PROJ_LABEL" = '' ]
}

@test "rows_worktree_ind matches a row keyed by the branch's sanitized (tmux) spelling" {
  # backend_project_key (tmux) derives pkey as wrk-<basename of the project path>
  _ROWS="$(make_row wrk-repo__feature_foo wrk-repo feature_foo x ◆ /p 0)"

  run rows_worktree_ind "someorg/repo" "feature/foo"
  [ "$output" = '◆' ]
}

@test "rows_worktree_ind matches a row keyed by the branch's verbatim (aoe) spelling" {
  _ROWS="$(make_row wrk-repo__feature/foo wrk-repo feature/foo x ● /p 0)"

  run rows_worktree_ind "someorg/repo" "feature/foo"
  [ "$output" = '●' ]
}

@test "rows_worktree_ind is blank when no row matches the project or branch" {
  _ROWS="$(make_row wrk-repo__other wrk-repo other x ◆ /p 0)"

  run rows_worktree_ind "someorg/repo" "feature/foo"
  [ "$output" = ' ' ]
}
