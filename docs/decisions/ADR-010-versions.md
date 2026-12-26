# ADR-010 — The versions of the port, what a change of the scoring means for one, and how one is published

**Date:** 2026-12-24
**Status:** Accepted — taken by the navigator in the place of the owner, who confirmed `v0.6.0` as the first version on 2026-12-24 and pushes its tag

## Context

A version of the tool is published by a tag (story 66): the binaries of a release, an image and what
`go install` builds all answer that version. Three things had to be settled before the first tag.

The repository is a fork. Every clone of it carries the 22 tags of the original, `v0.2.0` to
`v0.5.0`, each on a commit of the Rust code. None is on the remote of the fork, and the contract
forbids pushing one.

A pipeline uses the tool in two ways that a new version touches differently. The ratchet
(`--check --baseline REF`, ADR-005) analyzes the revision and the working tree with the same binary,
so a version that weighs an issue otherwise weighs it so on both sides, and nothing is new for that
alone. An absolute gate (`--check` with a grade or a severity and no revision), a grade that a README
shows and a document of `--json` that a program kept are compared with what an earlier version
said, and there a change of the scoring shows as a change of the code that nobody made.

The document of `--json` already says what it was made with: `schema_version` for its shape,
`scoring_version` for the values of the levels, the formula of the score and the rule of the grade,
and `analyzer_version` for the build.

## Decision

**Versions are `vMAJOR.MINOR.PATCH`, and the first of the port is `v0.6.0`.** It is above the last of
the original, so that no name that means a commit of the Rust code in a clone of the fork ever means
another commit here. A tag is pushed by the owner and by nobody else: no workflow, task or agent
creates, moves or deletes one (contract). The workflow of the release publishes nothing for a tag
that is not a version above `v0.5.0`, or whose commit is not in the history of the default branch,
and none for a preview such as `v0.6.0-rc.1`, which the scheme does not have. It publishes nothing
either for a tag whose version is not the one that the README of its commit installs: the lines of
the README that install, download or run a version are what a person copies, and a release that
they do not name would send that person to the one before. `scripts/release-tag.sh` holds that
the version in the `go install` lines of the README is the tag, and the test of the README, which
`mise run check` runs on the commit of the tag before anything is published, holds that every
other line that downloads, runs or names a version has that same one, in any form; so the two
together refuse a tag that differs from any of them.

**The tag publishes, and only after the check of every change.** The workflow of the release runs
on a tag that the owner pushes. Before anything is built it refuses a tag that is no version of the
port, as said above; then it runs `mise run check`, `mise run release-check` and
`mise run install-check`, and only the job that follows them may write, so that a failure publishes
nothing. It publishes the binaries for Linux and for macOS on amd64 and arm64 and for Windows on
amd64, with their checksums and the notes of what changed, and an image for Linux on both. Windows
on arm64 can be built and cannot be run by anyone here, so it waits for a runner that tests it.
Each of them answers the same version with `--version`, with the commit and the date of the
commit; what `go install` builds answers the version alone, since Go records no commit there.

**The image has the command and git, and reads a project that another user owns.** It is built from
Alpine, named by its digest, with git and the binary of the release, and runs as a user that is not
root. Git refuses to read a repository that another user owns, which is every project that a person
mounts into a container. So the image, and not the command, tells git that every directory is safe
(`safe.directory = *` in the configuration of git for the whole image): the container holds only
what was mounted into it. On the machine of a person that refusal stays theirs to lift.

**While the major version is 0, the minor one tells a pipeline that it has something to read.** A
release raises the minor version when, for the same code, options and configuration, it can change a
grade, the severity of an issue or what makes two issues the same in a comparison; when it changes
the exit status of a gate; or when it removes or renames a flag, or a field of the document, or
changes what one means. Every other release raises the patch version: a correction that changes no
finding, a new flag, a new field, and the words of the texts. The texts are for people and may change
in any release; a program reads `--json`.

**The two numbers of the document follow the same line.** `scoring_version` changes in every release
that can change a grade, a severity or the identity of an issue for the same input, and
`schema_version` in every release that removes or renames a field or changes its meaning; a field
that is only added changes neither. The notes of such a release say which of the two changed and
what moved on the projects that the port is validated on.

**A pipeline names the version that it runs** — the tag of the image, or `@vX.Y.Z` for
`go install` — and takes a new one on purpose. The ratchet needs nothing else: both of its sides are
read by the binary that runs.

**`v1.0.0` waits for the scoring to have been used.** It is tagged when the owner says that the
findings held on real projects for long enough, and the rule for what is breaking after it is
decided then, with what was learned.

## Alternatives considered

- **Start again at `v0.1.0`** — rejected: the original never had that tag, but it has `v0.2.0` and
  what follows, so the second release of the port would need a name that every clone of the fork
  already gives to a commit of the Rust code. A person would have to delete tags that they did not
  create, or would push the wrong ones.
- **`v1.0.0` for the first version** — rejected: it promises a scoring that stays, and the rules of
  the port were chosen on four projects and one reader. After 1.0 a correction of a false positive
  that changes a grade would be a major version, which in Go changes the path of the module.
- **A version by date** — rejected: `go install` and the proxy of Go modules need a semantic
  version in the tag.
- **Every change of the scoring as a major version from the start** — rejected for the same reason
  as `v1.0.0`: at this age of the rules, most releases change one.
- **No rule, and the notes of each release say what changed** — rejected: a pipeline that takes
  patch versions by itself has to be able to trust that none changes a grade.

## Consequences

- The first tag is `v0.6.0`, though nothing of the port was ever `v0.1.0`: the README says that the
  numbering continues the one of the original, which is where the tool comes from.
- A release that corrects a false positive is a minor version while the major one is 0. That is
  most of what is to come, and the patch versions will be few.
- An absolute gate may pass in one minor version and fail in the next for the same code. The notes
  of the release are where a person learns why, and the ratchet is the gate that an upgrade does not
  move.
- Whoever changes a level, the formula, the rule of the grade, a threshold or the identity of an
  issue changes `scoring_version` in the same commit; a test that keeps the document of a small
  project is what notices a change that forgot it.
- The refusal of the workflow protects against a tag of the port that is wrong, and not against a
  tag of the original that is pushed: GitHub runs the workflow of the commit that a tag names, and
  those commits carry the release workflow of the original. It would stop where it publishes a
  crate, since this repository has no secret for that. A rule for tags on GitHub closes it: since
  2026-12-24 the ruleset "No tag of the original (v0.2.* to v0.5.0)" of the repository refuses the
  creation of a tag named `v0.2.*`, `v0.3.*`, `v0.4.*` or `v0.5.0`, by anyone, which is every tag
  that a clone of the fork has. The navigator created it with the yes of the owner, who can remove
  it in the settings of the repository; it is no file of this repository, so nothing here notices
  when it is gone.
- The image is also tagged `latest`, and that tag follows the last release that ran: running the
  workflow of an older version again moves it back. The README names the version in every line and
  a test refuses `latest` there, so nothing of the repository tells a person to run it.
- A version `v2.0.0` needs `/v2` at the end of the path of the module, or `go install` refuses it;
  nothing checks that yet, and it is decided with `v1.0.0`.
- `analyzer_version` in a document of a released binary starts with `v`, as the version that
  `go install` records does; and the image of a first tag is private on GitHub until the owner
  makes its package public.
