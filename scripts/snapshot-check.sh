#!/usr/bin/env bash
# Checks what `goreleaser release --snapshot` left in dist/ and in Docker: that the binary of this machine and the image
# answer the version, the commit and its date, that each archive and the image have the licences, and that the image reads the
# history of a project of another user that is mounted read only. It removes the images.
set -euo pipefail
export LC_ALL=C # what is read here may have any byte, and by another language a tool may stop at one or leave its line out
cd "$(dirname "$0")/.."

fail() {
  echo "$1" >&2
  exit 1
}

field() { sed "s/.*\"$1\":\"\([^\"]*\)\".*/\1/" dist/metadata.json; }
version="$(field version)" commit="$(field commit)"
images="ghcr.io/br-arruda/golang-coupling"
image="$images:v$version-$(docker version --format '{{.Server.Arch}}')"

directory="$(mktemp -d)"
project="$directory/project" said="$directory/said" wrong="$directory/wrong"
mkdir "$project"
cleanup() {
  rm -rf "$directory"
  for tag in "v$version" latest; do
    docker image rm "$images:$tag-amd64" "$images:$tag-arm64" >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

# The linker ignores a wrong name in `-X`, so only the binary itself shows that it got its version.
want="golang-coupling v$version (commit ${commit:0:12} of "
binaries=(dist/golang-coupling_"$(go env GOHOSTOS)"_"$(go env GOHOSTARCH)"_*/golang-coupling)
got="$("${binaries[0]}" --version)"
[[ $got == "$want"????-??-??* ]] || fail "The binary of the snapshot answers '$got', want '$want' and a date"
echo "The binary of the snapshot answers '$got'"

of_image="$(docker run --rm "$image" --version)"
[[ $of_image == "$want"* ]] || fail "The image of the snapshot answers '$of_image', want '$want'"
for name in LICENSE THIRD_PARTY_LICENSES; do
  docker run --rm --entrypoint cat "$image" "/usr/share/licenses/golang-coupling/$name" | cmp - "$name" || fail "The image of the snapshot has not $name as it is here"
  for archive in dist/golang-coupling_*.tar.gz; do
    tar -xOzf "$archive" "$name" | cmp - "$name" || fail "$archive has not $name as it is here"
  done
done
[ "$(docker run --rm --entrypoint id "$image" -u)" != 0 ] || fail "The image of the snapshot runs as root"

# The project is made here, and is no clone of this repository: what is checked out may be of any history. That of a pull
# request is a merge whose first parent is the default branch, whatever it holds, and another may have one commit.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.com GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.com
now="$(date +%s)"
commit_of() { # <days ago> <message>
  GIT_AUTHOR_DATE="$((now - $1 * 86400)) +0000" GIT_COMMITTER_DATE="$((now - $1 * 86400)) +0000" \
    git -C "$project" commit --quiet --all --message "$2"
}
git -C "$project" init --quiet
mkdir -p "$project/internal/rates" "$project/internal/web"
printf 'module example.com/shop\n' >"$project/go.mod"
printf 'package rates\n\nvar Current int\n\nfunc Now() int { return Current }\n' >"$project/internal/rates/rates.go"
printf 'package web\n' >"$project/internal/web/web.go"
git -C "$project" add .
commit_of 3 "two packages"
printf 'package web\n\nimport "example.com/shop/internal/rates"\n\nfunc Show() int { return rates.Now() }\n' >"$project/internal/web/web.go"
commit_of 2 "one calls the other"
printf 'package web\n\nimport "example.com/shop/internal/rates"\n\nfunc Reset() { rates.Current = 0 }\n' >"$project/internal/web/web.go"
commit_of 1 "one writes a variable of the other"
chmod -R a+rX "$directory"

# reads <what only its history gives> <flags>
reads() {
  local want="$1"
  shift
  docker run --rm --volume "$project:/workspace:ro" "$image" "$@" >"$said" 2>"$wrong" ||
    fail "The image fails with $*: $(cat "$wrong")"
  if [ -s "$wrong" ] || grep -aq "history was not read" "$said" || ! grep -aqF -- "$want" "$said"; then
    fail "The image does not read the history with $*, want '$want': $(cat "$wrong" "$said")"
  fi
}
reads "Packages: 2" --summary
reads "  New: 1" --baseline HEAD~1
reads "3 of 3 commits of the branch" --history=3
echo "The image of the snapshot answers the same, and reads the history of a project mounted read only"
