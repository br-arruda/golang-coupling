#!/usr/bin/env bash
# Asks lint-automation.sh about a repository made for it, first with no mistake, and then with one at a time.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/lint-automation.sh"
directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null
export SHELLCHECK_OPTS='--exclude=SC2086' ZIZMOR_NO_EXIT_CODES=true # what a machine has is not of the repository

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
  lines bin/after '#!/bin/bash' 'if true; then # shellcheck disable=SC2086 # the words are many' '  echo $1' 'fi'
  lines bin/text '#!/bin/bash' "echo 'Write # shellcheck disable=SC2086 above the line.'"
  lines bin/five '#!/usr/local/bin/bash5' 'echo "$1"'
  lines bin/python '#!/usr/bin/env python3' 'print($1'
  lines notes.txt 'Write # shellcheck disable=SC2086 above the line.'
  lines .gitignore 'ignored/' '.github/actionlint.yml'
  lines ignored/tool.sh 'echo $1'
  lines "$action" 'name: greet' 'description: greets' 'inputs:' '  who:' '    description: a name' 'runs:' '  using: composite' '  steps:' \
    '    - run: echo "$WHO"' '      shell: bash' '      env:' '        WHO: ${{ inputs.who }}'
  lines "$workflow" 'name: w' 'on: push' 'permissions: {}' 'concurrency:' '  group: w' 'jobs:' '  a:' '    name: a' '    runs-on: mine' '    steps:' \
    '      - uses: actions/cache@v5 # zizmor: ignore[unpinned-uses] the tag is of this test' '        with: {path: a, key: a}' '      - run: echo "$HOME"'
  lines .github/zizmor.yml 'rules:' '  dangerous-triggers:' '    ignore:' '      - other.yml:3 # it runs no code of the pull request'
  lines .github/actionlint.yaml 'self-hosted-runner:' '  labels:' '    # The machine that the project has.' '    - mine'
  lines .github/workflows/shells.yml 'name: shells' 'on: push' 'permissions: {}' 'concurrency:' '  group: s' 'defaults: {run: {shell: sh}}' 'jobs:' '  a:' \
    '    name: a' '    runs-on: mine' '    steps:' '      - {run: echo "$HOME", shell: &strict "bash -e {0}"}' '      - {run: echo "$HOME", shell: *strict}' \
    '      - {run: print($1, shell: python}' \
    '      - {run: print($1, shell: "/usr/bin/env python3 {0}"}'
  lines lib/run '#!/bin/sh' 'echo "$1"'
  ln -s lib/run linked.sh
  ln -s lib directory.sh
  ln -s nowhere lost.sh
}

fail() {
  echo "$1" >>"$directory/failures"
}

sound "$directory/sound"
"$script" >"$directory/said" 2>&1 || fail "A repository with no mistake is refused: $(cat "$directory/said")"

# refuses_one <what it has to say> <directory> <file> <line>...
refuses_one() {
  local want="$1" at="$2" said
  cp -R "$directory/sound" "$at"
  cd "$at"
  if [ "$3" = link ]; then
    mkdir -p "$(dirname "$4")"
    ln -sf "$5" "$4"
    lines "$(dirname "$4")/$5" "${@:6}"
  else
    lines "${@:3}"
  fi
  if said="$("$script" 2>&1)"; then
    fail "This passes, want '$want': $(printf '\n  %s' "${@:3}")"
  elif ! LC_ALL=C grep -aqF -- "$want" <<<"$said"; then
    fail "This is refused with no '$want': $(printf '\n  %s' "${@:3}")$(printf '\n%s' "$said")"
  fi
  echo "$want" >>"$directory/asked"
}

# refuses <what it has to say> [link <link>] <file> <line>...: the same repository with this file in the place of its own, four at a
# time. With a link, that is what leads to the file, whose path is from there.
count=0
refuses() {
  count=$((count + 1))
  refuses_one "$1" "$directory/$count" "${@:2}" &
  [ $((count % 4)) -ne 0 ] || wait
}

# shellcheck disable=SC2016 # each line is written as it is
{
  refuses SC2086 "a tool.sh" '#!/usr/bin/env bash' 'echo $1'
  refuses SC2086 deep/down/tool.bash '#!/usr/bin/env bash' 'echo $1'
  for shell in '#!/bin/sh' '#! /bin/dash -e' '#!/usr/bin/env bash' '#!/usr/bin/env -S bash -e' '#!/bin/ksh'; do
    refuses SC2086 bin/tool "$shell" 'echo $1'
  done
  refuses SC2086 bin/tool '#!/usr/local/bin/bash5' 'echo $1'
  # No linter reads the first ones, and the last ones are not known. None is passed over in silence.
  for shell in '#!/bin/zsh' '#!/usr/bin/fish' '#!/bin/csh'; do
    refuses SC1071 bin/tool "$shell" 'echo $1'
  done
  for shell in '#!/bin/rbash' '#!/usr/bin/env -S other -e' '#!/opt/other'; do
    refuses SC1008 bin/tool "$shell" 'echo "$1"'
  done
  for file in tool.SH tool.zsh tool.bats .envrc; do
    refuses SC2086 "$file" 'echo $1'
  done

  composite=('name: greet' 'description: greets' 'runs:' '  using: composite' '  steps:')
  refuses SC2086 "$action" "${composite[@]}" '    - run: echo $HOME' '      shell: bash'
  refuses SC2086 other/action.yaml "${composite[@]}" '    - run: echo $HOME' '      shell: bash'
  refuses '"who" is not defined' "$action" "${composite[@]}" '    - run: echo "$WHO"' '      shell: bash' '      env:' '        WHO: ${{ inputs.who }}'
  refuses unpinned-uses "$action" "${composite[@]}" '    - uses: actions/checkout@v4'
  refuses "failed to load" "$action" "${composite[@]}" '    - run: echo' # with no shell
  refuses SC2086 "$workflow" 'on: push' 'jobs:' '  a:' '    runs-on: mine' '    steps:' '      - run: echo $HOME'

  not_read="no linter reads a step with this shell"
  for shell in '/bin/bash {0}' '/bin/bash -e {0}' '/usr/bin/env bash {0}' 'sudo bash {0}' 'zsh {0}' Bash pwsh '${{ inputs.shell }}'; do
    refuses "action.yml:7: $not_read" "$action" "${composite[@]}" '    - run: echo $HOME' "      shell: $shell"
    refuses "with no path: $shell" "$workflow" 'on: push' 'jobs:' '  a:' '    runs-on: mine' '    steps:' '      - run: echo $HOME' "        shell: $shell"
  done
  for shell in 'bash\t{0}' 'sh\n{0}' ' bash {0}'; do # actionlint says nothing of these
    refuses "with no path: $shell" "$workflow" 'on: push' 'jobs:' '  a:' '    runs-on: mine' '    steps:' '      - run: echo $HOME' "        shell: \"$shell\""
  done
  refuses "w.yml:2: $not_read" "$workflow" 'on: push' 'defaults: {run: {shell: "zsh {0}"}}' 'jobs:' '  a:' '    runs-on: mine' '    steps:' '      - run: echo $HOME'
  refuses "w.yml:5: $not_read" "$workflow" 'on: push' 'jobs:' '  a:' '    runs-on: mine' '    defaults: {run: {shell: "zsh {0}"}}' '    steps:' '      - run: echo $HOME'

  refuses SC2086 link linked.sh lib/run 'echo $1'
  refuses SC2086 link other/action.yml greet "${composite[@]}" '    - run: echo $HOME' '      shell: bash'

  no_reason="a rule is turned off with no reason"
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086' 'echo $1'
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086 # SC2086 SC2035' 'echo $1'
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086 # the words are many' '# shellcheck disable=SC2154' 'echo $1 "$a"'
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086' '# shellcheck disable=SC2086' 'echo $1'
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck disable=SC2086 # shellcheck disable=SC2154' 'echo $1'
  refuses "$no_reason" bin/tool '#!/bin/sh' 'if true; then # shellcheck disable=SC2086' '  echo $1' 'fi'
  refuses "$no_reason" bin/tool '#!/bin/sh' 'for a in "$@"; do # shellcheck disable=SC2086' '  echo $1 "$a"' 'done'
  refuses "$no_reason" bin/tool '#!/bin/sh' 'f() { # shellcheck disable=SC2086' '  echo $1' '}' 'f a'
  refuses "$no_reason" bin/tool '#!/bin/sh' '# shellcheck shell=bash' 'echo "${1^^}"' # it hides what sh does not have
  refuses "$no_reason" "$action" "${composite[@]}" '    - uses: actions/checkout@v4 # zizmor: ignore[unpinned-uses]' '      with: {persist-credentials: false}'
  refuses "$no_reason" "$action" "${composite[@]}" '    - run: |' '        # shellcheck disable=SC2086' '        echo $HOME' '      shell: bash'
  refuses "$no_reason" "$action" "${composite[@]}" '    - run: "# shellcheck disable=SC2086\necho $HOME one two"' '      shell: bash'
  refuses "$no_reason" "$action" "${composite[@]}" '    - run: "# \x73hellcheck disable=SC2086\necho $HOME"' '      shell: bash'
  refuses "zizmor.yml:3: a rule is turned off with no reason" zizmor.yml 'rules:' '  dangerous-triggers:' '    disable: true'
  refuses "zizmor.yml:5: a rule is turned off with no reason" .github/zizmor.yml 'rules:' '  dangerous-triggers:' '    ignore:' '      - one.yml # it runs no code' '      - other.yml'
  refuses "actionlint.yaml:4: a rule is turned off with no reason" .github/actionlint.yaml 'paths:' '  "**/w.yml":' '    ignore:' "      - 'a # in the pattern'"
  refuses "actionlint.yaml:4: a rule is turned off with no reason" .github/actionlint.yaml 'paths:' '  "**/w.yml":' '    ignore:' '      - .*:'
  refuses "actionlint.yaml:1: a rule is turned off with no reason" .github/actionlint.yaml '{paths: {"**/w.yml": {ignore: [a]}}}'
  refuses "actionlint.yaml:4: a rule is turned off with no reason" link .github/actionlint.yaml ../lax 'paths:' '  "**/w.yml":' '    ignore:' '      - .*:'
  refuses "zizmor.yml:3: a rule is turned off with no reason" link .github/zizmor.yml ../lax 'rules:' '  dangerous-triggers:' '    disable: true'
  refuses "git ignores it" .github/actionlint.yml 'paths: {}'
  refuses "it is not read here" .shellcheckrc '# Each script says what it expects.' 'disable=SC2154'
}

wait
[ "$(wc -l <"$directory/asked")" -eq "$count" ] || fail "Of the $count mistakes, only $(wc -l <"$directory/asked") were asked about"
if [ -s "$directory/failures" ]; then
  cat "$directory/failures" >&2
  exit 1
fi
echo "The $count mistakes in the scripts, the actions and what turns a rule off are told"
