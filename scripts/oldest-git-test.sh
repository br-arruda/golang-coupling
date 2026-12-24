#!/usr/bin/env bash
# Runs the tests with the oldest git that is supported, 2.34, in a container of the system that has it, Ubuntu 22.04. It needs
# Docker. The Go, the modules and the cache of builds are those of this machine, and nothing else of it can be written. What it
# is given goes to `go test`, as in `scripts/oldest-git-test.sh -run Sparse ./internal/churn`; with nothing, it runs every test.
set -euo pipefail
cd "$(dirname "$0")/.."

image="ubuntu:22.04@sha256:f8094bc50f643efc04935a4bc01e4050c7e117cfaefc6653c8215aa876f7762f"
root="$PWD" goroot="$(go env GOROOT)" modules="$(go env GOMODCACHE)" builds="$(go env GOCACHE)"
go mod download
# In a linked worktree the repository is elsewhere, and the tests read the attributes of the files that they keep.
repository="$(git rev-parse --path-format=absolute --git-common-dir)"
mkdir -p "$builds"

# The tests run as the user of this machine: git refuses a repository of another, and root may read what is closed to all.
docker run --rm --interactive \
  --volume "$root:$root:ro" --volume "$repository:$repository:ro" --volume "$goroot:$goroot:ro" --volume "$modules:$modules:ro" \
  --volume "$builds:$builds" --workdir "$root" \
  --env "PATH=$goroot/bin:/usr/sbin:/usr/bin:/sbin:/bin" --env GOROOT="$goroot" --env GOMODCACHE="$modules" --env GOCACHE="$builds" \
  --env GOPROXY=off --env GOTOOLCHAIN=local --env HOME=/tmp \
  "$image" bash -euo pipefail -s -- "$(id -u)" "$(id -g)" "${@:-./...}" <<'IN_THE_CONTAINER'
user="$1" group="$2"
shift 2
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends git >/dev/null 2>&1
version="$(git version)"
echo "$version"
[[ $version == "git version 2.34."* ]] || { echo "Want git 2.34" >&2; exit 1; }

# The result of a test is kept with what it read, and git is not of that. As `-v` also tells each test that passed, those
# are left out here.
status=0
setpriv --reuid "$user" --regid "$group" --clear-groups go test -v -count=1 "$@" 2>&1 </dev/null |
  tee /tmp/tests.txt | grep -vE '^(=== |PASS$)|^ *--- PASS: ' || status=$?
echo "Skipped with this git, for the reasons above:"
grep -E '^ *--- SKIP: ' /tmp/tests.txt || echo "none"
exit "$status"
IN_THE_CONTAINER
