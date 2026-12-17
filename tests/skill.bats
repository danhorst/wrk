load 'test_helper'

setup() {
  ROOT="$(cd "$BATS_TEST_TMPDIR" && pwd -P)"
  KEG="$ROOT/candidate keg"
  OPT_PREFIX="$ROOT/opt/wrk"
  SKILL="$OPT_PREFIX/libexec/skills/wrk-workspaces"
  WRK="$ROOT/commands/wrk"
  RELEASE_SCRIPT="$ROOT/release-wrk"
  local repo="${WRK_SCRIPT%/*}"

  mkdir -p "$KEG/bin" "$KEG/libexec/skills" "$ROOT/opt" "$ROOT/commands" "$ROOT/tools"
  ln -s "$KEG" "$OPT_PREFIX"
  ln -s "$OPT_PREFIX/bin/wrk" "$WRK"
  ln -s "$(ruby -rrbconfig -e 'print RbConfig.ruby')" "$ROOT/tools/ruby"

  cat > "$ROOT/tools/wrk" <<'SCRIPT'
#!/bin/sh
exit 99
SCRIPT
  chmod +x "$ROOT/tools/wrk"
  export PATH="$ROOT/tools:$PATH"
  export HOME="$ROOT/home"
  mkdir -p "$HOME"

  sed 's/^VERSION=.*/VERSION="2.6.0"/' "$WRK_SCRIPT" > "$RELEASE_SCRIPT"
  cp "$RELEASE_SCRIPT" "$KEG/bin/wrk"
  chmod +x "$KEG/bin/wrk"
  ruby -e 'print File.read(ARGV[0]).sub("SKILL_ROOT = nil", "SKILL_ROOT = #{ARGV[1].dump}")' \
    "$repo/libexec/wrk_skill.rb" "$OPT_PREFIX/libexec/skills" > "$KEG/libexec/wrk_skill.rb"
  cp "$repo/libexec/wrk_workspaces.rb" "$KEG/libexec/"
  cp -R "$repo/skills/wrk-workspaces" "$KEG/libexec/skills/"
}

stub_probes() {
  export WRK_TEST_LOG="$ROOT/probes"
  export WRK_TEST_PROBE="$ROOT/probe.rb"
  cat > "$WRK_TEST_PROBE" <<'RUBY'
require "json"

File.open(ENV.fetch("WRK_TEST_LOG"), "a") { |log| log.puts(ARGV.join(" ")) }
raise "controlling terminal was retained" unless Process.getsid == Process.pid
raise "stdin was retained" unless !STDIN.tty? && STDIN.read.empty?
sleep(3) if ENV["WRK_TEST_SLOW"] == "1"

case ARGV
when ["--version"]
  puts "wrk #{ENV.fetch('WRK_TEST_VERSION', '2.6.0')}"
when ["--capabilities", "--json"]
  puts JSON.generate(schema_version: JSON.parse(ENV.fetch("WRK_TEST_SCHEMA", "1")),
                     operation: "capabilities", result: "capabilities", ok: true,
                     repository: nil, workspace: nil, error: nil, runtime_setup: false,
                     operations: %w[ensure context register])
else
  abort "unexpected probe"
end
RUBY
  cat > "$ROOT/probe-dispatch" <<'BASH'
case "${1:-}" in
  --version|--capabilities) exec ruby "$WRK_TEST_PROBE" "$@" ;;
esac
BASH
  sed "/^set -euo pipefail$/r $ROOT/probe-dispatch" "$RELEASE_SCRIPT" > "$KEG/bin/wrk"
}

@test "installed wrk links each harness to the skill through the stable prefix" {
  run "$WRK" skill check
  [ "$status" -eq 0 ]
  [ -z "$(ls -A "$HOME")" ]

  for harness in codex claude copilot; do
    run "$WRK" skill install "$harness"
    [ "$status" -eq 0 ]
    [ "$(readlink "$HOME/.$harness/skills/wrk-workspaces")" = "$SKILL" ]
  done
  run "$WRK" skill install codex
  [ "$status" -eq 0 ]
  [ -z "$output" ]

  # Replace the keg and remove the previous one. The existing link still works.
  cp -R "$KEG" "$ROOT/new keg"
  rm "$OPT_PREFIX"
  ln -s "$ROOT/new keg" "$OPT_PREFIX"
  rm -r "$KEG"
  [ -f "$HOME/.codex/skills/wrk-workspaces/SKILL.md" ]
  run "$WRK" skill check
  [ "$status" -eq 0 ]
}

@test "install and uninstall preserve unrelated entries, and uninstall removes an owned dangling link" {
  local codex="$HOME/.codex/skills/wrk-workspaces"
  local claude="$HOME/.claude/skills/wrk-workspaces"
  local copilot="$HOME/.copilot/skills/wrk-workspaces"
  mkdir -p "$claude" "${copilot%/*}"
  printf 'personal\n' > "$claude/SKILL.md"
  ln -s "$ROOT/unrelated" "$copilot"

  run "$WRK" skill install claude
  [ "$status" -eq 0 ]
  [[ "$output" == *'Preserving unrelated skill entry'* ]]
  run "$WRK" skill install copilot
  [ "$status" -eq 0 ]
  [[ "$output" == *'Preserving unrelated skill entry'* ]]
  run "$WRK" skill install codex
  [ "$status" -eq 0 ]

  rm -r "$SKILL"
  [ -L "$codex" ]
  [ ! -e "$codex" ]
  run "$WRK" skill install codex
  [ "$status" -eq 1 ]
  [[ "$output" == *'packaged skill is missing'* ]]
  stub_probes
  for harness in codex claude copilot codex; do
    run "$WRK" skill uninstall "$harness"
    [ "$status" -eq 0 ]
  done
  [ ! -L "$codex" ]
  [ ! -e "$WRK_TEST_LOG" ]
  [ "$(cat "$claude/SKILL.md")" = personal ]
  [ "$(readlink "$copilot")" = "$ROOT/unrelated" ]
}

@test "old and development wrk builds only receive the version probe" {
  stub_probes
  for version in 2.5.1 2.6.0+dev.abcdef; do
    export WRK_TEST_VERSION="$version"
    run "$WRK" skill install codex
    [ "$status" -eq 1 ]
    [[ "$output" == *'packaged release of wrk 2.6.0'* ]]
  done
  [ "$(cat "$WRK_TEST_LOG")" = $'--version\n--version' ]
  [ ! -e "$HOME/.codex" ]
}

@test "a non-integer or incompatible protocol leaves the home directory untouched" {
  stub_probes
  for schema in 1.0 2; do
    export WRK_TEST_SCHEMA="$schema"
    run "$WRK" skill install codex
    [ "$status" -eq 1 ]
    [[ "$output" == *'did not advertise workspace protocol 1'* ]]
  done
  [ "$(cat "$WRK_TEST_LOG")" = $'--version\n--capabilities --json\n--version\n--capabilities --json' ]
  [ ! -e "$HOME/.codex" ]
}

@test "the detached probes share a single five-second deadline" {
  stub_probes
  export WRK_TEST_SLOW=1
  run "$WRK" skill check
  [ "$status" -eq 1 ]
  [[ "$output" == *'exceeded five seconds'* ]]
  [ "$(cat "$WRK_TEST_LOG")" = $'--version\n--capabilities --json' ]
  [ -z "$(ls -A "$HOME")" ]
}

@test "invalid skill arguments exit before probing or creating links" {
  stub_probes
  run "$WRK" skill check --json
  [ "$status" -eq 2 ]
  run "$WRK" skill install unsupported
  [ "$status" -eq 2 ]
  run "$WRK" skill uninstall
  [ "$status" -eq 2 ]
  [ ! -e "$WRK_TEST_LOG" ]
  [ -z "$(ls -A "$HOME")" ]
}
