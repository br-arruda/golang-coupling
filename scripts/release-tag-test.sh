#!/usr/bin/env bash
# Asks release-tag.sh about names and commits, in a repository made for it. It makes no tag: the script takes a name.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/release-tag.sh"
directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT
cd "$directory"
export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com

git init --quiet .
# merged <text of the README>: a commit of the default branch with it, which is the last from then on
merged() {
  printf '%s\n' "$1" >README.md
  git add README.md
  git commit --quiet --allow-empty --message "$1"
  git update-ref refs/remotes/origin/master HEAD
  last="$(git rev-parse HEAD)"
}
installs() { printf 'It is installed by:\n\ngo install example.com/tool/cmd/tool@%s' "$1"; }

failures=0
fail() {
  echo "$1" >&2
  failures=$((failures + 1))
}

accepts() {
  "$script" "$@" >"$directory/said" 2>&1 || fail "$* is refused, want it accepted: $(cat "$directory/said")"
}

# refuses <what it has to say> <tag> <commit>
refuses() {
  local want="$1" status=0
  shift
  "$script" "$@" >"$directory/said" 2>&1 || status=$?
  if [ "$status" -ne 1 ] || [ "$(wc -l <"$directory/said")" -ne 1 ] || ! LC_ALL=C grep -aqF -- "$want" "$directory/said"; then
    fail "$* exits with $status and says '$(cat "$directory/said")', want 1 and one line with '$want'"
  fi
}

for tag in v0.5.1 v0.6.0 v0.10.0 v1.0.0 v10.20.30; do
  merged "$(installs "$tag")"
  accepts "$tag" "$last"
done
merged "$(installs v0.6.0)"
first="$last"
merged "$(installs v0.6.1)"
accepts v0.6.0 "$first"
accepts v0.6.1 "$last"

for tag in v0.5.0 v0.4.2 v0.4.99 v0.0.1; do
  refuses "of the original" "$tag" "$last"
done
for tag in 0.6.0 v0.6 v1 v0.6.0-rc.1 v0.6.0+build v00.6.0 v0.06.0 V0.6.0 vlatest latest v0.6.0.1 "v0.6.0 " ""; do
  refuses "is not a version" "$tag" "$last"
done
git commit --quiet --allow-empty --message "not merged"
refuses "not in the history of origin/master" v0.6.1 "$(git rev-parse HEAD)"
refuses "not in the history of origin/master" v0.6.0 0123456789012345678901234567890123456789

# The README is the one of the commit, whatever the directory has.
printf 'go install example.com/tool/cmd/tool@v0.7.0\n' >README.md
refuses "installs v0.6.1: write v0.7.0" v0.7.0 "$last"
merged "$(installs v0.6.1), and $(installs v0.7.0)"
refuses "installs v0.6.1 v0.7.0: write v0.7.0" v0.7.0 "$last"
for text in "It names no version" "$(installs latest)" "cargo install tool"; do
  merged "$text"
  refuses "installs no version: write v0.6.0" v0.6.0 "$last"
done

[ "$failures" -eq 0 ] || exit 1
echo "The tags that may publish a release are told from those that may not"
