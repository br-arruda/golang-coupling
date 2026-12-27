#!/usr/bin/env bash
# Runs on this system the tests of the packages that start git, with the settings that the git of Windows has as it is
# installed: `core.autocrlf` is true, in the file of the system, so a checkout ends the lines of a text with "\r\n", and each
# repository that it makes has `core.symlinks` as false, so a link is a file with where it leads. It needs no Docker, and
# nothing of the configuration of this machine is read or changed. What it is given goes to `go test`, as in
# `scripts/windows-git-test.sh -run Prepared ./internal/analysis`; with nothing, it runs every test of these packages.
#
# It cannot show the system itself, which only the workflow has: the paths with "\", the names that Windows refuses, the
# permissions, the files that stay open, and the time of its machines.
set -euo pipefail
cd "$(dirname "$0")/.."

git="$(command -v git)"
aside="$(mktemp -d)"
trap 'rm -rf "$aside"' EXIT
mkdir "$aside/bin" "$aside/template"

# The runners of GitHub trust every directory in this file too.
printf '[core]\n\tautocrlf = true\n[safe]\n\tdirectory = *\n' >"$aside/system.gitconfig"
# On Windows `git init` tries to make a link, cannot, and writes this in the configuration of the repository. No configuration of
# a person or of a system does the same: a test may ask for none, as internal/gittest does for the repositories that it makes.
# What the template of a repository has in `config` is where git starts that configuration, before the first checkout of a clone.
printf '[core]\n\tsymlinks = false\n' >"$aside/template/config"

# The git that the tests and the command find first. It hands over to the one of this machine, so a signal finds that one. The
# variables are given to each git, as a test may start it with none of those that it has.
cat >"$aside/bin/git" <<IN_THE_PLACE_OF_GIT
#!/bin/sh
export GIT_CONFIG_SYSTEM="\${GIT_CONFIG_SYSTEM:-$aside/system.gitconfig}" GIT_TEMPLATE_DIR="$aside/template"
export GIT_CONFIG_GLOBAL="\${GIT_CONFIG_GLOBAL:-/dev/null}"
for each do # "--template=" asks for none, and would win over the variable
  shift
  [ "\$each" != --template= ] || each="--template=$aside/template"
  set -- "\$@" "\$each"
done
exec "$git" "\$@"
IN_THE_PLACE_OF_GIT
chmod +x "$aside/bin/git"
export PATH="$aside/bin:$PATH"

# Without this the task would pass and show nothing, where a git reads its settings otherwise.
git init --quiet --template= "$aside/repository"
[[ "$(git -C "$aside/repository" config core.symlinks) $(git -C "$aside/repository" config core.autocrlf)" == "false true" ]] ||
  { echo "The git of the tests does not have the settings of the one of Windows" >&2; exit 1; }

if (($# == 0)); then
  # Those whose tests are built with one of the two packages that start git, and internal/gittest itself.
  # shellcheck disable=SC2016 # the variable is one of the template
  tests='{{$tested := .ForTest}}{{range .Deps}}{{if or (eq . "MODULE/internal/churn") (eq . "MODULE/internal/gittest")}}{{println $tested}}{{end}}{{end}}'
  packages="$(go list -test -f "${tests//MODULE/$(go list -m)}" ./... | sort -u)"
  read -ra those <<<"${packages//$'\n'/ }"
  set -- ./internal/gittest "${those[@]}"
fi
# The result of a test is kept with what it read, and git is not of that.
scripts/run-tests.sh -count=1 "$@"
