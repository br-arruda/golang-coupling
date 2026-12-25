#!/usr/bin/env bash
# Says whether a tag may publish a release and, in one line, why not. It only reads: it makes, moves and removes no tag.
#
#   scripts/release-tag.sh v0.6.0 "$(git rev-parse HEAD)"
set -euo pipefail
export LC_ALL=C # what is read here may have any byte, and by another language a tool may stop at one or leave its line out

tag="$1" commit="$2"
branch=origin/master

refuse() {
  echo "The tag '$tag' publishes nothing: $1" >&2
  exit 1
}

number='(0|[1-9][0-9]*)'
if ! [[ $tag =~ ^v$number\.$number\.$number$ ]]; then
  refuse "it is not a version, which is vMAJOR.MINOR.PATCH, as v0.6.0"
fi
major="${BASH_REMATCH[1]}" minor="${BASH_REMATCH[2]}" patch="${BASH_REMATCH[3]}"
if ((major == 0 && (minor < 5 || (minor == 5 && patch == 0)))); then
  refuse "v0.5.0 and the versions before it are of the original in Rust, whose tags are in every clone of this fork"
fi
if ! git merge-base --is-ancestor "$commit" "$branch" 2>/dev/null; then
  refuse "its commit $commit is not in the history of $branch, so it did not pass by a pull request"
fi
installed="$(git show "$commit:README.md" 2>/dev/null | sed -nE 's/^.*go install [^ ]+@(v[0-9][^ ,`]*).*$/\1/p' | sort -u | tr '\n' ' ' || true)"
installed="${installed% }"
if [ "$installed" != "$tag" ]; then
  refuse "the README of its commit installs ${installed:-no version}: write $tag in every line of the README that installs, downloads or runs a version, and tag the commit that has it"
fi
