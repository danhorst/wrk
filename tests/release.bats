setup() {
  command -v sd >/dev/null || skip 'release tooling requires sd'
  export HOME="$BATS_TEST_TMPDIR/home" GIT_CONFIG_NOSYSTEM=1
  export GIT_CONFIG_GLOBAL=/dev/null GIT_ALLOW_PROTOCOL=file
  export REAL_GIT="$(command -v git)"
  mkdir -p "$HOME/bin" "$HOME/repo/scripts"
  cd "$HOME/repo"
  cp "$BATS_TEST_DIRNAME/../scripts/release" scripts/
  git init -q -b main
  git config user.name Fixture
  git config user.email release@example.invalid
  echo 2.6.0 > VERSION
  cat >CHANGELOG.md <<'NOTES'
## [Unreleased]

### Added
- Candidate notes

## [2.6.0] - 2026-12-17

- Older notes

[Unreleased]: https://github.com/danhorst/wrk/compare/v2.6.0...HEAD
NOTES
  git add .
  git commit -qm baseline
  git tag v2.6.0
  # No remote. Record the intended publication without running git push.
  cat >"$HOME/bin/git" <<'SH'
#!/bin/sh
if [ "$1" = push ]; then
  echo "$*" >> "$HOME/publish"
  exit 0
fi
exec "$REAL_GIT" "$@"
SH
  chmod +x "$HOME/bin/git"
  export PATH="$HOME/bin:$PATH"
}

@test "release promotes only the version and changelog and names both refs" {
  scripts/release v2.7.0
  [ "$(cat VERSION)" = 2.7.0 ]
  grep -Fx '[Unreleased]: https://github.com/danhorst/wrk/compare/v2.7.0...HEAD' CHANGELOG.md
  grep -Fx '[2.7.0]: https://github.com/danhorst/wrk/compare/v2.6.0...v2.7.0' CHANGELOG.md
  grep -F '## [2.7.0] - ' CHANGELOG.md
  [ "$(git diff --name-only HEAD^ HEAD)" = $'CHANGELOG.md\nVERSION' ]
  [ "$(git rev-parse v2.7.0^{commit})" = "$(git rev-parse main)" ]
  [ "$(cat "$HOME/publish")" = 'push --atomic origin refs/heads/main refs/tags/v2.7.0' ]
}

@test "release refuses a different branch or an existing tag before changing files" {
  git switch -qc prep
  run scripts/release v2.7.0
  [ "$status" -ne 0 ]
  git diff --exit-code HEAD
  git switch -q main
  run scripts/release v2.6.0
  [ "$status" -ne 0 ]
  git diff --exit-code HEAD
  [ ! -e "$HOME/publish" ]
}
