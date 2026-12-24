---
name: release
description: Prepare a golang-coupling version when the user requests a release. Only the owner creates and pushes the tag; read this before anything that touches a tag.
argument-hint: "[version]"
---

# Release golang-coupling

A version is published by a tag `vMAJOR.MINOR.PATCH` that the owner pushes
([ADR-010](../../../docs/decisions/ADR-010-versions.md)). The workflow
[.github/workflows/release.yml](../../../.github/workflows/release.yml) then refuses a tag that is
no version of this tool, runs the check of every change, and publishes the binaries, the image and
the notes. An agent prepares a release and never makes one:

- Do not create, move, delete or push a tag, and publish nothing to a registry. When a release is
  asked for, do what is below and hand the tag to the owner.
- The first version of the port is `v0.6.0`: every clone of the fork has the tags of the original,
  `v0.2.0` to `v0.5.0`, on commits of the Rust code. Never push one of them. Push a branch by its
  name, never with `--tags`.
- The number says what a pipeline has to read (ADR-010). While the major version is 0, the minor one
  rises when a release can change a grade, a severity, the identity of an issue or the exit status
  of a gate, or removes or renames a flag or a field of the document. Anything else is a patch.

## Before the tag

```bash
mise run check           # the check of every change
mise run release-check   # the archives and the images of every platform, built and not published; it needs Docker
mise run install-check   # what `go install` gives from this commit
```

The README of the commit names the version of the tag, in every line that installs it.
The commit of the tag is in the history of `master`, and the three pass on it: the workflow runs
them again, and publishes nothing when one fails. When `scoring_version` or `schema_version`
changed since the last version, the notes of the release say what moved.

## After the first tag

The image is `ghcr.io/br-arruda/golang-coupling`. A new package starts private on GitHub: the owner
makes it public once, in the settings of the package.
