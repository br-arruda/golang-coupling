#!/usr/bin/env bash
# Runs what the README says of a release on what `goreleaser release --snapshot` left in dist/ and in Docker, with the
# version of the snapshot in the place of the one that the README names: the download of an archive, which is a copy here,
# the names of all the archives, and each line of the image.
set -euo pipefail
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
lines=0
while IFS= read -r line; do
  (cd "$project" && PATH="$directory/bin:$PATH" DOCKER="$docker" NAMED="$named_image" BUILT="$built_image" bash -euo pipefail -c "$line") >"$directory/said" 2>"$directory/wrong" </dev/null ||
    fail "The README says '$line', and it fails: $(cat "$directory/wrong")"
  if [ -s "$directory/wrong" ] || ! grep -q '^Not Analyzed' "$directory/said"; then
    fail "The README says '$line', and it answers: $(cat "$directory/wrong" "$directory/said")"
  fi
  lines=$((lines + 1))
done < <(scripts/readme-block.sh image | of_snapshot)
echo "The $lines lines of the README for the image run"
