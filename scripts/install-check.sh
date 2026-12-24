#!/usr/bin/env bash
# Installs the command as `go install` does from the repository, at the commit that is checked out, and into a directory of
# its own. Go makes a module of the whole repository and refuses it for a single file whose name it does not take, wherever
# the file is, so nothing else shows that a tag could not be installed.
set -euo pipefail
cd "$(dirname "$0")/.."

module="$(go list -m)"
commit="$(git rev-parse HEAD)"
directory="$(mktemp -d)"
trap 'rm -rf "$directory"' EXIT

# With no tag: where one is of this commit, as in the workflow of a release, Go would answer it in place of the commit.
git clone --quiet --bare --no-tags . "$directory/repository"
# In a workflow the commit that is checked out is of no branch, and a clone has only what branches lead to.
git push --quiet --force "$directory/repository" "$commit:refs/heads/checked"

known="$(go env GOMODCACHE)/cache/download" proxies="$(go env GOPROXY)"
# No download of the module is kept, and this copy of the repository stands for the one on GitHub.
export GOMODCACHE="$directory/modules" GOFLAGS=-modcacherw GOBIN="$directory" GOPRIVATE="$module" GOPROXY="file://$known,$proxies"
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0="url.file://$directory/repository.insteadOf" GIT_CONFIG_VALUE_0="https://$module"
(cd "$directory" && go install "$module/cmd/golang-coupling@$commit")

got="$("$directory/golang-coupling" --version)"
if [[ $got != *"(commit ${commit:0:12} "* ]]; then
  echo "What go install gives answers '$got', want the commit ${commit:0:12}" >&2
  exit 1
fi
echo "What go install gives answers '$got'"
