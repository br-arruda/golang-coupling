#!/usr/bin/env bash
# Runs `go test` with what it is given, and tells after it which tests were skipped, how long each package took, and which
# tests were the slowest. The workflow, `mise run check` and `scripts/oldest-git-test.sh` run the tests by this script, so the
# limit of time is the same for all.
set -euo pipefail

# The time that the tests of one package may take: `go test` ends the package, and names the test that it was in. Its own limit,
# of ten minutes, was passed on Windows, where a program starts many times slower and the tests start thousands. This one is
# to be at least twice what the slowest package takes there, as one run of a job may be much slower than another. On 2026-12-25,
# at 36857d1, that was internal/churn with 418 seconds, so these 900 are 2.15 times it; cmd/golang-coupling took 386, and
# internal/analysis 309. When a package passes half of the limit, make its tests start fewer programs, as those of
# internal/analysis were, in place of a longer limit here.
limit=15m
slowest=30

all="$(mktemp)"
below="" settings=""
trap 'rm -f "$all"; [ -z "$below" ] || rm -rf "$below"; [ -z "$settings" ] || rm -f "$settings"' EXIT

# On macOS the temporary directory is below a link, and on Windows it is written in two ways, so what compares the name that a
# test has with the one that git or the system gives fails there alone. With this it fails on every system.
if [ -n "${TESTS_BELOW_A_LINK:-}" ]; then
  below="$(mktemp -d "${GOTMPDIR:-${TMPDIR:-/tmp}}/tests-XXXXXX")"
  mkdir "$below/directory"
  ln -s "$below/directory" "$below/link"
  export TMPDIR="$below/link"
  unset GOTMPDIR # the tests take it before the other one
fi

# The runners of GitHub trust every directory in the configuration of git, on Linux and Windows in that of the system, so there git
# refuses no repository of another owner unless the test undoes it. With this a test that does not fails on every machine.
if [ -n "${TESTS_TRUST_EVERY_DIRECTORY:-}" ]; then
  settings="$(mktemp)"
  printf '[safe]\n\tdirectory = *\n' >"$settings"
  export GIT_CONFIG_SYSTEM="$settings"
fi

# A test that skips itself is silent without `-v`, which also tells each one that passed: those are left out here.
#
# The output has any byte, as a test may print a name that is no text. By the language of the machine the awk of macOS stops at
# one that is of no character, and grep leaves its line out, so all that reads the output does it in the language C, where each
# byte is a character and the numbers have a point. With -a grep goes on after a zero.
status=0
go test -v -timeout "$limit" "$@" 2>&1 </dev/null | tee "$all" | LC_ALL=C grep -avE '^(=== |PASS$)|^ *--- PASS: ' || status=$?
export LC_ALL=C

echo
echo "Skipped, for the reasons above:"
grep -aE '^ *--- SKIP: ' "$all" || echo "none"
echo
echo "The time of each package, of the $limit that it may take:"
# "ok" and "FAIL" have a tab after them where they are of a package, and FAIL is alone where it is of the whole.
awk -F '\t' '/^(ok|FAIL)[ \t]*\t/ && $3 != "" { print "  " $3 "\t" $2 }' "$all" | sort -rn
echo
echo "The $slowest slowest tests, with those that they run inside them:"
# The line of a package comes after those of its tests.
awk -F '\t' '
  /^--- (PASS|FAIL): / { split($0, words, " "); time[++count] = substr(words[4], 2, length(words[4]) - 3); name[count] = words[3] }
  /^(ok|FAIL)[ \t]*\t/ { for (i = 1; i <= count; i++) printf "%8.2fs  %s %s\n", time[i], $2, name[i]; count = 0 }
' "$all" | sort -rn | awk -v most="$slowest" 'NR <= most'
exit "$status"
