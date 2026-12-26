#!/usr/bin/env bash
# Runs what the README says of a release on what `goreleaser release --snapshot` left in dist/ and in Docker, with the
# version of the snapshot in the place of the one that the README names: the download of an archive, which is a copy here,
# the names of all the archives, and each line of the image.
set -euo pipefail
export LC_ALL=C # what is read here may have any byte, and by another language a tool may stop at one or leave its line out
cd "$(dirname "$0")/.."

fail() {
  echo "$1" >&2
  exit 1
}

version="$(sed 's/.*"version":"\([^"]*\)".*/\1/' dist/metadata.json)"
named="$(scripts/readme-block.sh go | sed -n 's/^go install .*@v\([^ ]*\)$/\1/p')"
[ -n "$named" ] || fail "The README installs no version with go install"
of_snapshot() { sed "s/${named//./\\.}/$version/g"; }

archives="$(grep -oE 'golang-coupling_[0-9.]+_[a-z0-9_]+\.(tar\.gz|zip|txt)' README.md | of_snapshot | sort -u)"
built="$(cd dist && printf '%s\n' golang-coupling_*.tar.gz golang-coupling_*.zip golang-coupling_*_checksums.txt | sort -u)"
[ "$archives" = "$built" ] || fail "The README names other files than a release has: $(diff <(echo "$archives") <(echo "$built"))"

directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT

# The address is the one that GitHub gives to a file of a release, so only the file is of the snapshot.
mkdir "$directory/bin" "$directory/archive"
cat >"$directory/bin/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
if [ "$1" != -fsSLO ] || [[ $2 != "$RELEASE"/* ]]; then
  echo "curl $*: want $RELEASE" >&2
  exit 1
fi
cp "$DIST/${2##*/}" .
CURL
chmod +x "$directory/bin/curl"
scripts/readme-block.sh archive | of_snapshot >"$directory/archive.sh"
if [ "$(uname -sm)" = "Linux x86_64" ]; then
  release="https://$(go list -m)/releases/download/v$version"
  (cd "$directory/archive" && PATH="$directory/bin:$PATH" RELEASE="$release" DIST="$OLDPWD/dist" bash -euo pipefail "$directory/archive.sh") >"$directory/said"
  answer="$(tail -n 1 "$directory/said")"
  [[ $answer == "golang-coupling v$version (commit "* ]] ||
    fail "The archive of the README answers '$answer', want the version v$version and its commit"
  echo "The archive that the README downloads answers '$answer'"
else
  echo "The archive that the README downloads runs only on Linux on amd64, so its lines were not run"
fi

project="$directory/project"
cp -R cmd/golang-coupling/testdata/shop "$project"
of_shop() { git -C "$project" -c user.name=test -c user.email=test@example.com -c core.hooksPath= "$@"; }
of_shop init --quiet
of_shop add --all
of_shop commit --quiet --message "a shop"
chmod -R a+rX "$project"
# A line of the README runs the image that the snapshot built here, and never one of a registry: not even one that was
# fetched before, under another tag. The snapshot has an image for each platform, and a release one name for both.
cat >"$directory/bin/docker" <<'DOCKER'
#!/usr/bin/env bash
set -euo pipefail
refuse() {
  echo "docker $*: want one 'docker run' of $NAMED, with no --pull" >&2
  exit 1
}
[ "$1" = run ] || refuse "$@"
arguments=() images=0
for argument in "${@:2}"; do
  case "$argument" in
    "$NAMED") argument="$BUILT" images=$((images + 1)) ;;
    --pull | --pull=*) refuse "$@" ;;
  esac
  arguments+=("$argument")
done
[ "$images" = 1 ] || refuse "$@"
exec "$DOCKER" run --pull never "${arguments[@]}"
DOCKER
chmod +x "$directory/bin/docker"
docker="$(command -v docker)"
named_image="ghcr.io/br-arruda/golang-coupling:v$version"
built_image="$named_image-$(docker version --format '{{.Server.Arch}}')"
# as_told <project> <line of the README>
as_told() {
  (cd "$1" && PATH="$directory/bin:$PATH" DOCKER="$docker" NAMED="$named_image" BUILT="$built_image" bash -euo pipefail -c "$2") \
    >"$directory/said" 2>"$directory/wrong" </dev/null
}
# reads <project> <line of the README>
reads() {
  as_told "$1" "$2" || fail "The README says '$2', and it fails: $(cat "$directory/wrong")"
  if [ -s "$directory/wrong" ] || ! grep -aq '^Not Analyzed' "$directory/said"; then
    fail "The README says '$2', and it answers: $(cat "$directory/wrong" "$directory/said")"
  fi
}
image_lines="$(scripts/readme-block.sh image | of_snapshot)"
lines=0
while IFS= read -r line; do
  reads "$project" "$line"
  lines=$((lines + 1))
done <<<"$image_lines"
echo "The $lines lines of the README for the image run"

# What the README says of the image, in prose.
prose="$(tr '\n' ' ' <README.md)"
if ! [[ $prose =~ "The image is Alpine "([0-9]+\.[0-9]+)" with ".*" "([0-9]+)" MB to download and "([0-9]+)" MB unpacked" ]]; then
  fail "The README does not say what the image is built from and its size"
fi
base="${BASH_REMATCH[1]}" download="${BASH_REMATCH[2]}" unpacked="${BASH_REMATCH[3]}"
bases="$(sed -nE 's/^FROM .*alpine:([0-9]+\.[0-9]+)\..*/\1/p' Dockerfile | sort -u)"
[ "$bases" = "$base" ] || fail "The README says that the image is Alpine $base, and the Dockerfile has '$bases'"
# Docker reads the digest of the base and not the number beside it, so the image has the last word.
has="$(docker run --rm --pull never --entrypoint cat "$built_image" /etc/alpine-release)"
[[ $has == "$base".* ]] || fail "The README says that the image is Alpine $base, and it is $has"

# about <what> <MB that the README says> <bytes>: a quarter more or less is the same size, and twice is another.
about() {
  local megabytes=$((($3 + 500000) / 1000000))
  ((4 * $3 >= 3 * $2 * 1000000 && 4 * $3 <= 5 * $2 * 1000000)) || fail "The README says $2 MB for $1, and it is $megabytes MB"
  echo "The README says $2 MB for $1, and it is $megabytes MB"
}
# The size that Docker tells depends on how it stores images, so what is measured is what the image holds.
for architecture in amd64 arm64; do
  container="$(docker create --pull never --platform "linux/$architecture" "$named_image-$architecture")"
  docker export "$container" >"$directory/image.tar"
  docker rm "$container" >/dev/null
  about "the image of $architecture, unpacked" "$unpacked" "$(wc -c <"$directory/image.tar")"
  about "the image of $architecture, to download" "$download" "$(gzip -c "$directory/image.tar" | wc -c)"
done

summary="$(head -n 1 <<<"$image_lines")"
closed="$directory/closed" linked="$directory/linked"
cp -R "$project" "$closed"
chmod -R go-rwx "$closed"
if as_told "$closed" "$summary" || ! grep -aq "permission denied" "$directory/wrong"; then
  fail "The README says that the image cannot read a project that is closed to other users, and it answers: $(cat "$directory/wrong" "$directory/said")"
fi
# shellcheck disable=SC2016 # the option is taken as it is written
option="$(grep -oE '`--user [^`]+`' README.md | tr -d '`')"
[ -n "$option" ] || fail "The README does not say how the image reads a project that is closed to other users"
reads "$closed" "${summary/docker run /docker run $option }"
! grep -aq "history was not read" "$directory/said" || fail "With $option the image does not read the history: $(cat "$directory/said")"
echo "The image reads a project that is closed to other users with $option"

of_shop worktree add --quiet "$linked"
chmod -R a+rX "$linked"
reads "$linked" "$summary"
grep -aq "history was not read" "$directory/said" || fail "The README says that the image finds no history in a linked worktree, and it answers: $(cat "$directory/said")"
echo "The image finds no history in a linked worktree, as the README says"
