#!/usr/bin/env bash
# Asks run-tests.sh to read the output of tests that name what is no text. The tools of each system take such a byte in their own
# way when they read by the language of the machine: the awk of macOS stops, and the grep of Linux leaves the line out. So here
# each of them refuses to read by it, and one that a change adds without LC_ALL=C is told on every system.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/run-tests.sh"
directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT
mkdir "$directory/tools"

for tool in awk column comm cut egrep fgrep fold grep head join nl paste rev sed sort tail tr uniq wc; do
  real="$(command -v "$tool")" || continue
  cat >"$directory/tools/$tool" <<SH
#!/bin/sh
if [ "\${LC_ALL:-}" != C ]; then
  echo "$tool reads by the language of the machine: give it LC_ALL=C" >&2
  exit 2
fi
exec '$real' "\$@"
SH
done

# The go of this test has one test that skips itself, one that fails and one that passes, and ends as `go test` does then.
cat >"$directory/tools/go" <<'SH'
#!/bin/sh
printf '=== RUN   TestOdd\n    odd_test.go:7: mkdir /tmp/x\377: illegal byte sequence\n--- SKIP: TestOdd (0.00s)\n'
printf '=== RUN   TestZero\n    zero_test.go:9: got \000 and \355\240\200\n--- FAIL: TestZero (1.50s)\nFAIL\nFAIL\texample.com/a\t2.500s\n'
printf '=== RUN   TestLast\n--- PASS: TestLast (0.25s)\nPASS\nok  \texample.com/b\t10.125s\nFAIL\n'
exit 1
SH
chmod +x "$directory/tools/"*

{
  printf '    odd_test.go:7: mkdir /tmp/x\377: illegal byte sequence\n--- SKIP: TestOdd (0.00s)\n'
  printf '    zero_test.go:9: got \000 and \355\240\200\n--- FAIL: TestZero (1.50s)\nFAIL\nFAIL\texample.com/a\t2.500s\n'
  printf 'ok  \texample.com/b\t10.125s\nFAIL\n'
  printf '\nSkipped, for the reasons above:\n--- SKIP: TestOdd (0.00s)\n'
  printf '\nThe time of each package, of the 15m that it may take:\n  10.125s\texample.com/b\n  2.500s\texample.com/a\n'
  printf '\nThe 30 slowest tests, with those that they run inside them:\n'
  printf '    1.50s  example.com/a TestZero\n    0.25s  example.com/b TestLast\n'
} >"$directory/want"

status=0
LC_ALL=C.UTF-8 PATH="$directory/tools:$PATH" "$script" ./... >"$directory/said" 2>&1 || status=$?
if [ "$status" -ne 1 ] || ! cmp -s "$directory/said" "$directory/want"; then
  echo "run-tests.sh exits with $status, want 1 as go does, and says other than what is wanted:" >&2
  diff --text "$directory/want" "$directory/said" | LC_ALL=C sed -n l >&2 || true
  exit 1
fi
echo "The output of the tests is read whatever bytes it has"
