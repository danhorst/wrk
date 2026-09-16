WRK_SCRIPT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)/wrk"

load_wrk() {
  # shellcheck disable=SC1090
  source "$WRK_SCRIPT"
}
