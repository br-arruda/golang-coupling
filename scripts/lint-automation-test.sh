#!/usr/bin/env bash
# Asks lint-automation.sh about a repository made for it, first with no mistake, and then with one at a time.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/lint-automation.sh"
directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null

# lines <file> <line>...: a file with these lines, in a directory that is made
lines() {
  mkdir -p "$(dirname "$1")"
  printf '%s\n' "${@:2}" >"$1"
}

# What is right in each place that is read. The files of a repository may have any name.
action=.github/actions/greet/action.yml workflow=.github/workflows/w.yml
# shellcheck disable=SC2016 # each line is written as it is
sound() {
  mkdir "$1"
  cd "$1"
  git init --quiet .
  lines "a tool.sh" '#!/usr/bin/env bash' 'echo "$1"'
  lines bin/tool '#!/bin/sh -e' '# shellcheck disable=SC2086 # the words are many arguments' 'echo $1'
  lines bin/other '#!/usr/bin/env -S bash -e' '# The words are many arguments.' '# shellcheck disable=SC2086' 'echo $1'
  lines bin/python '#!/usr/bin/env python3' 'print($1'
  lines notes.txt 'Write # shellcheck disable=SC2086 above the line.'
  lines .gitignore 'ignored/'
  lines ignored/tool.sh 'echo $1'
  lines "$action" 'name: greet' 'description: greets' 'inputs:' '  who:' '    description: a name' 'runs:' '  using: composite' '  steps:' \
    '    - run: echo "$WHO"' '      shell: bash' '      env:' '        WHO: ${{ inputs.who }}'
  lines "$workflow" 'name: w' 'on: push' 'permissions: {}' 'concurrency:' '  group: w' 'jobs:' '  a:' '    name: a' '    runs-on: mine' '    steps:' \
    '      - uses: actions/cache@v5 # zizmor: ignore[unpinned-uses] the tag is of this test' '        with: {path: a, key: a}' '      - run: echo "$HOME"'
  lines .github/zizmor.yml 'rules:' '  dangerous-triggers:' '    ignore:' '      - other.yml:3 # it runs no code of the pull request'
  lines .github/actionlint.yaml 'self-hosted-runner:' '  labels:' '    # The machine that the project has.' '    - mine'
  lines .shellcheckrc '# Each script says what it expects.' 'disable=SC2154' 'enable=check-unassigned-uppercase'
}

failures=0
fail() {
  echo "$1" >&2
  failures=$((failures + 1))
}

sound "$directory/sound"
"$script" >"$directory/said" 2>&1 || fail "A repository with no mistake is refused: $(cat "$directory/said")"

# refuses <what it has to say> <file> <line>...: the same repository with this file in the place of its own
refuses() {
  local want="$1"
  cd "$directory"
  rm -rf "$directory/wrong"
  cp -R "$directory/sound" "$directory/wrong"
  cd "$directory/wrong"
  lines "${@:2}"
  if "$script" >"$directory/said" 2>&1; then
    fail "This passes, want '$want': $(printf '\n  %s' "${@:2}")"
  elif ! grep -qF -- "$want" "$directory/said"; then
    fail "This is refused with no '$want': $(printf '\n  %s' "${@:2}")$(printf '\n%s' "$(cat "$directory/said")")"
  fi
}

# shellcheck disable=SC2016 # each line is written as it is
{
  refuses SC2086 "a tool.sh" '#!/usr/bin/env bash' 'echo $1'
  refuses SC2086 deep/down/tool.bash '#!/usr/bin/env bash' 'echo $1'
  for shell in '#!/bin/sh' '#! /bin/dash -e' '#!/usr/bin/env bash' '#!/usr/bin/env -S bash -e' '#!/bin/ksh'; do
    refuses SC2086 bin/tool "$shell" 'echo $1'
  done
  refuses SC1071 bin/tool '#!/bin/zsh' 'echo $1' # no linter reads it

  composite=('name: greet' 'description: greets' 'runs:' '  using: composite' '  steps:')
  refuses SC2086 "$action" "${composite[@]}" '    - run: echo $HOME' '      shell: bash'
  refuses SC2086 other/action.yaml "${composite[@]}" '    - run: echo $HOME' '      shell: bash'
  refuses '"who" is not defined' "$action" "${composite[@]}" '    - run: echo "$WHO"' '      shell: bash' '      env:' '        WHO: ${{ inputs.who }}'
  refuses unpinned-uses "$action" "${composite[@]}" '    - uses: actions/checkout@v4'
  refuses "failed to load" "$action" "${composite[@]}" '    - run: echo' # with no shell
  refuses SC2086 "$workflow" 'on: push' 'jobs:' '  a:' '    runs-on: mine' '    steps:' '      - run: echo $HOME'

  refuses "bin/tool:2: a rule is turned off with no reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086' 'echo $1'
  refuses "bin/tool:3: a rule is turned off with no reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086 # the words are many' '# shellcheck disable=SC2154' 'echo $1 "$a"'
  refuses "$action:6: a rule is turned off with no reason" "$action" "${composite[@]}" '    - uses: actions/checkout@v4 # zizmor: ignore[unpinned-uses]'
  refuses "$action:7: a rule is turned off with no reason" "$action" "${composite[@]}" '    - run: |' '        # shellcheck disable=SC2086' '        echo $HOME' '      shell: bash'
  refuses "zizmor.yml:3: a rule is turned off with no reason" zizmor.yml 'rules:' '  dangerous-triggers:' '    disable: true'
  refuses "zizmor.yml:5: a rule is turned off with no reason" .github/zizmor.yml 'rules:' '  dangerous-triggers:' '    ignore:' '      - one.yml # it runs no code' '      - other.yml'
  refuses "actionlint.yaml:4: a rule is turned off with no reason" .github/actionlint.yaml 'paths:' '  "**/w.yml":' '    ignore:' "      - 'a # in the pattern'"
  refuses ".shellcheckrc:1: a rule is turned off with no reason" .shellcheckrc 'disable=SC2154'
}

[ "$failures" -eq 0 ] || exit 1
echo "The mistakes in the scripts, the actions and what turns a rule off are told"
