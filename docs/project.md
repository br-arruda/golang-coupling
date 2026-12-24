# Vision

## Problem

People who write Go have no trustworthy coupling signal. `cargo-coupling` gives a Rust project a
health grade and a list of unbalanced couplings, based on Vlad Khononov's model (integration
strength, distance and volatility), but it only reads Rust. Whoever reviews a Go codebase still has
to read the code to judge its modularity.

The first and main motivator is `br-arruda/xp-mcp-server`, a Go repository written entirely by AI
agents. When nobody reviews the code line by line, the owner needs a signal to observe and trust.

## Solution

Someone who develops in Go runs one command in the folder of the project and gets a coupling health
grade, the list of the unbalanced spots with the cause of each, and where to start. The tool offers
for Go everything `cargo-coupling` offers for Rust: the report in the terminal, JSON, the interactive
web panel, the history of the grade over time, the comparison against an earlier version with a gate
for CI, and the output for AI agents.

## Users

- Anyone who develops in Go: a public, open-source tool, as `cargo-coupling` is for Rust.
- The owner, on their own Go repositories.
- The owner's team at work, in code review and in CI.
- AI agents and CI pipelines, which consume the result (JSON, the output for AI, the exit code).

## Goals

- [ ] **It runs on real Go projects.** The whole analysis runs without failing on the owner's
  repositories, first of all `xp-mcp-server`, and on well-known open-source Go projects, and delivers
  the grade and the issues.
- [ ] **A signal one can trust.** A reviewer accepts the result without rereading the code: normal Go
  constructs are not reported as defects, and the report declares what was not analyzed.
- [ ] **Parity with the original.** Every command and every output of `cargo-coupling` exists for Go.
- [ ] **Easy adoption.** An outsider installs it with one command and turns on the gate in CI in a few
  minutes, without knowing Rust.

## Constraints

- The tool is written in Go; `cargo-coupling` is the reference of behaviour. See the recorded
  decisions.
- It derives from `nwiizo/cargo-coupling`, under the MIT license: the license and the notice of the
  original copyright stay.
- One maintainer. AI agents write the code, working on their own; the owner decides the stories, the
  priority and the acceptance, and does not review code line by line.
- No calendar date. The owner asked for the largest end-to-end delivery each working session can
  give.
- Well-known Go projects are the filter for false positives. The owner suggested Helm, Jaeger and
  Grafana, and any of them may be replaced by another recognized Go project when it is hard to work
  with. A finding on them is examined as a possible false positive, and is removed only when it is
  wrong for every project: the detector is never tuned for a project to reach a grade.

## Out of scope

- Languages other than Go. Rust stays with `cargo-coupling`.
- Changing the analyzed code. The tool reports and suggests; it does not refactor.
- A hosted service. The tool runs on the machine of who uses it and in CI.
- The Japanese output of the original (`--japanese`), until someone asks for it.
