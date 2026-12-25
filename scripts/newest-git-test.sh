#!/usr/bin/env bash
# Runs the tests with a git as new as the one of the runners of GitHub, 2.56, in a container that has it, and with their setting
# that trusts every directory. The git of a person is often older, and the words of git change. It needs Docker. The Go, the
# modules and the cache of builds are those of this machine, and nothing else of it can be written. What it is given goes to
# `go test`, as in `scripts/newest-git-test.sh -run Refus ./internal/churn`; with nothing, it runs every test. When the runners
# have another git, which the log of the workflow tells, take the image of that one.
set -euo pipefail
cd "$(dirname "$0")/.."

image="alpine/git@sha256:9715cfe170c5ace9f686bf65e325bca30296b8ad7ba20a910e4db2df17a224d5"
root="$PWD" goroot="$(go env GOROOT)" modules="$(go env GOMODCACHE)" builds="$(go env GOCACHE)"
go mod download
# In a linked worktree the repository is elsewhere, and the tests read the attributes of the files that they keep.
repository="$(git rev-parse --path-format=absolute --git-common-dir)"
mkdir -p "$builds"

# As the user of this machine, as root may read what is closed to all. The image has the C library of Alpine, so nothing is linked with C.
# No test may reach a network, as the tool never does, so the container has none.
docker run --rm --interactive --network none --user "$(id -u):$(id -g)" --entrypoint sh \
  --volume "$root:$root:ro" --volume "$repository:$repository:ro" --volume "$goroot:$goroot:ro" --volume "$modules:$modules:ro" \
  --volume "$builds:$builds" --workdir "$root" \
  --env "PATH=$goroot/bin:/usr/sbin:/usr/bin:/sbin:/bin" --env GOROOT="$goroot" --env GOMODCACHE="$modules" --env GOCACHE="$builds" \
  --env GOPROXY=off --env GOTOOLCHAIN=local --env CGO_ENABLED=0 --env HOME=/tmp --env GIT_CONFIG_SYSTEM=/tmp/trusting.gitconfig \
  "$image" -eu -s -- "${@:-./...}" <<'IN_THE_CONTAINER'
version="$(git version)"
echo "$version"
case "$version" in "git version 2.56."*) ;; *) echo "Want git 2.56" >&2; exit 1 ;; esac
printf '[safe]\n\tdirectory = *\n' >"$GIT_CONFIG_SYSTEM"
# The result of a test is kept with what it read, and git is not of that. The one that is skipped wants a `ps` that tells of one
# program, which Alpine has not.
go test -count=1 -timeout 15m -skip '^TestTheBrowserIsNotOfTheGroupThatTheTerminalEnds$' "$@" </dev/null
IN_THE_CONTAINER
