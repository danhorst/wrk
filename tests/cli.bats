bats_require_minimum_version 1.5.0
setup() {
  WRK="${WRK_BIN:-$BATS_TEST_DIRNAME/../wrk}"
  export HOME="$(cd "$BATS_TEST_TMPDIR" && pwd -P)/home"
  export WRK_PROJECT_ROOT="$HOME/projects" WRK_WORKTREE_ROOT="$HOME/work trees"
  export WRK_BACKEND=tmux WRK_VAULT_ROOTS="$HOME/notes"
  unset TMUX SSH_AUTH_SOCK
  mkdir -p "$HOME/bin" "$WRK_VAULT_ROOTS"
  git init -q -b main "$WRK_PROJECT_ROOT/org/my repo"
  touch "$WRK_VAULT_ROOTS/.wrk-vault"
  cat > "$HOME/bin/fzf" <<'SH'
#!/bin/sh
cat > "$HOME/rows"
printf '%s\n' "${KEY:-}"
if [ -n "$VAULT" ]; then tail -1 "$HOME/rows"; else head -1 "$HOME/rows"; fi
SH
  cat > "$HOME/bin/tmux" <<'SH'
#!/bin/sh
echo "$*" >> "$HOME/calls"
if [ "$1" = has-session ]; then test -n "$EXISTING"; fi
SH
  printf '#!/bin/sh\nexit 0\n' > "$HOME/bin/mise"
  chmod +x "$HOME/bin/"*
  export PATH="$HOME/bin:$PATH"
}

@test "project picker creates a detached session, tunes its window and attaches" {
  "$WRK" "my repo"
  grep -F "org/my repo" "$HOME/rows"
  grep -F "📓 notes" "$HOME/rows"
  tail -3 "$HOME/calls" > "$HOME/last"
  diff - "$HOME/last" <<EXPECTED
new-session -ds wrk-my_repo -c $WRK_PROJECT_ROOT/org/my repo
set-option -w -t =wrk-my_repo: allow-passthrough on
attach -d -t =wrk-my_repo
EXPECTED
}

@test "existing labeled vault session switches inside tmux without creating a project" {
  export TMUX=inside VAULT=1 EXISTING=1
  "$WRK" notes 'a.b'
  grep -Fx 'switch-client -t =wrk-vault-notes__a_b' "$HOME/calls"
  ! grep -F 'new-session' "$HOME/calls"
}

@test "ctrl-t names a session in the project directory" {
  export KEY=ctrl-t
  "$WRK" <<< 'fix-this'
  grep -Fx "new-session -ds wrk-my_repo__fix_this -c $WRK_PROJECT_ROOT/org/my repo" "$HOME/calls"
}

@test "unknown JSON operations and beads options stay out of the picker" {
  run --separate-stderr "$WRK" --ensur --json
  [ "$status" -ne 0 ]
  [[ "$output" == '{'* ]]
  run "$WRK" beads bad --json
  [ "$status" -ne 0 ]
  [[ "$output" == *'--actor'* ]]
  [ ! -e "$HOME/rows" ]
  [ ! -e "$HOME/calls" ]
}

@test "aoe restores an exact trashed session and attaches by id" {
  export WRK_BACKEND=aoe
  mkdir -p "$HOME/.config/agent-of-empires"
  export XDG_CONFIG_HOME="$HOME/.config"
  echo 'environment = ["SSH_AUTH_SOCK"]' > "$HOME/.config/agent-of-empires/config.toml"
  cat > "$HOME/bin/aoe" <<'SH'
#!/bin/sh
echo "$*" >> "$HOME/aoe-calls"
case "$*" in
  "session list-trash") [ -e "$HOME/restored" ] || echo "  0123456789  my repo" ;;
  "list --json") printf '[{"id":"0123456789","path":"%s/org/my repo/","title":"my repo","tool":"shell"}]\n' "$WRK_PROJECT_ROOT" ;;
  "session restore 0123456789") touch "$HOME/restored" ;;
esac
SH
  chmod +x "$HOME/bin/aoe"
  "$WRK" "my repo"
  grep -Fx 'session restore 0123456789' "$HOME/aoe-calls"
  grep -Fx 'session attach 0123456789' "$HOME/aoe-calls"
  ! grep -F 'add ' "$HOME/aoe-calls"
}

@test "version follows the compiled binary through symlinks and copies" {
  version=$("$WRK" --version)
  [[ "$version" =~ ^wrk\ [0-9]+\.[0-9]+\.[0-9]+(\+dev\.[0-9a-f]+(\.dirty)?)?$ ]]
  ln -s "$WRK" "$HOME/bin/linked"
  cp "$WRK" "$HOME/bin/copied"
  [ "$("$HOME/bin/linked" --version)" = "$version" ]
  [ "$("$HOME/bin/copied" --version)" = "$version" ]
}

@test "sessions and Git workspaces work without Beads, Dolt, Homebrew or aoe" {
  local repo="$HOME/source" dest="$HOME/assignment"
  git init -q -b main "$repo"
  git -C "$repo" -c user.name=Test -c user.email=test@example.com commit -q --allow-empty -m seed
  local tool
  for tool in git bash cat head tail; do
    ln -s "$(command -v "$tool")" "$HOME/bin/$tool"
  done

  (
    export PATH="$HOME/bin" WRK_BACKEND=auto BEADS_WORKSPACES="$HOME/graphs"
    "$WRK" "my repo"
    "$WRK" --capabilities --json
    "$WRK" --register --repo "$repo" --json
    "$WRK" --ensure --repo "$repo" --branch example --base HEAD --path "$dest" --json
    "$WRK" --context --repo "$dest" --json
    "$WRK" beads --help
    [ ! -e "$BEADS_WORKSPACES" ]
  )
  grep -Fx 'attach -d -t =wrk-my_repo' "$HOME/calls"
  [ -f "$dest/.git" ]
}
