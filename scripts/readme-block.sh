#!/usr/bin/env bash
# Prints a block of the README that a script proves: the one below the comment "proven by scripts/...: <name>".
set -euo pipefail
export LC_ALL=C # what is read here may have any byte, and by another language a tool may stop at one or leave its line out

name="$1"
block="$(awk -v end=": $name -->" '
  /^```/ && inside { exit }
  inside { print }
  /^```/ && found { inside = 1 }
  /^<!-- proven by / && substr($0, length($0) - length(end) + 1) == end { found = 1 }
' "$(dirname "$0")/../README.md")"
if [ -z "$block" ]; then
  echo "The README has no block that is proven as $name" >&2
  exit 1
fi
echo "$block"
