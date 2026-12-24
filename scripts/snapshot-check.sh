#!/usr/bin/env bash
# Checks what `goreleaser release --snapshot` left in dist/ and in Docker: that the binary of this machine and the image
# answer the version, the commit and its date, and that the image reads the history of a project of another user that is
# mounted read only. It removes the images.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() {
  echo "$1" >&2
  exit 1
}

field() { sed "s/.*\"$1\":\"\([^\"]*\)\".*/\1/" dist/metadata.json; }
version="$(field version)" commit="$(field commit)"
images="ghcr.io/br-arruda/golang-coupling"
image="$images:v$version-$(docker version --format '{{.Server.Arch}}')"

project="$(mktemp -d)"
cleanup() {
  rm -rf "$project"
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
[ "$(docker run --rm --entrypoint id "$image" -u)" != 0 ] || fail "The image of the snapshot runs as root"

git clone --quiet --no-local . "$project/clone"
chmod -R a+rX "$project"
for flags in --summary "--baseline HEAD~1" --history=3; do
  # shellcheck disable=SC2086 # a flag and its value are two words
  docker run --rm --volume "$project/clone:/workspace:ro" "$image" $flags >"$project/said" 2>"$project/wrong" ||
    fail "The image fails with $flags: $(cat "$project/wrong")"
  if [ -s "$project/wrong" ] || grep -q "history was not read" "$project/said"; then
    fail "The image does not read the history with $flags: $(cat "$project/wrong" "$project/said")"
  fi
done
echo "The image of the snapshot answers the same, and reads the history of a project mounted read only"
