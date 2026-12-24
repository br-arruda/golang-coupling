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
git commit --quiet --allow-empty --message first
first="$(git rev-parse HEAD)"
git commit --quiet --allow-empty --message last
last="$(git rev-parse HEAD)"
git update-ref refs/remotes/origin/master HEAD
git commit --quiet --allow-empty --message "not merged"
apart="$(git rev-parse HEAD)"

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
  if [ "$status" -ne 1 ] || [ "$(wc -l <"$directory/said")" -ne 1 ] || ! grep -qF -- "$want" "$directory/said"; then
    fail "$* exits with $status and says '$(cat "$directory/said")', want 1 and one line with '$want'"
  fi
}

for tag in v0.5.1 v0.6.0 v0.10.0 v1.0.0 v10.20.30; do
  accepts "$tag" "$last"
done
accepts v0.6.0 "$first"

for tag in v0.5.0 v0.4.2 v0.4.99 v0.0.1; do
  refuses "of the original" "$tag" "$last"
done
for tag in 0.6.0 v0.6 v1 v0.6.0-rc.1 v0.6.0+build v00.6.0 v0.06.0 V0.6.0 vlatest latest v0.6.0.1 "v0.6.0 " ""; do
  refuses "is not a version" "$tag" "$last"
done
refuses "not in the history of origin/master" v0.6.0 "$apart"
refuses "not in the history of origin/master" v0.6.0 0123456789012345678901234567890123456789

[ "$failures" -eq 0 ] || exit 1
echo "The tags that may publish a release are told from those that may not"
