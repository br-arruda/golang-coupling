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

## Interface

The web panel is the only screen of the product. This section is what its usability is judged
against; the navigator wrote it from the vision and from the spike on the panel, and the owner
confirms or corrects it.

- **Kind of product:** a tool on the machine of a developer, dense and organized as a code host is,
  and no page that presents a product.
- **Who uses it:** a person who writes or reviews Go code, looking at one project at a time.
- **Device:** the browser of a desktop or a laptop, served from the same machine. A phone is rare,
  and the panel has to stay readable there.
- **How often:** now and then — when a project is first looked at, before a refactoring, during a
  review — so nothing may depend on what the person learned the time before.
- **What a person comes to do:** say the grade of the project and why; find the worst issue and read
  the code that it is about; see what a package depends on and what depends on it; know what was not
  analyzed.

The rules that were settled for it are in [the UX contract](ux-contract.md).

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
- The model is the one of Vlad Khononov's book, "Balancing Coupling in Software Design", which the
  owner gave as the reference of its logic. Where the original and the book disagree, the book
  decides what a strength, a distance and a volatility mean, and the original decides the commands
  and the outputs.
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
- The design review of the original as one output (`--design`), and the sections of it that give a
  number or a judgment that nothing in the code backs: the review of a change takes its place
  (ADR-008). Decided in the place of the owner, who may ask for the rest.
- Of the web panel of the original: `--api-endpoint`, the views in three dimensions, the items inside
  a package, and what has no meaning for a Go package (ADR-009). Decided in the place of the owner,
  who may ask for the rest.

# Architecture

## System type

A command line program, run on the machine of who uses it and in CI. One of its modes starts a
local web server for the interactive panel.

## Layers

### Command line

- **Technology:** Go, `github.com/spf13/pflag`.
- **Runs on:** the terminal of who uses it and CI, on Linux, macOS and Windows.
- **Responsibility:** reads the flags and the path, chooses the mode, writes the output and the exit
  code.
- **Talks to:** the reading of the project, the balance and the outputs, by function calls.

### Reading of the project

- **Technology:** Go, with `go/parser`, `go/types` and `go/build` of the standard library: the types
  come from the source, and nothing is compiled (ADR-006). A `go.mod` and a `go.work` are read with
  `golang.org/x/mod/modfile`, the parser of the go command, so that the tool refuses what Go
  refuses.
- **Runs on:** the same process.
- **Responsibility:** finds the modules, the packages and the files of the project by walking its
  directories, for a fixed platform, and records each reference a package makes to another, with its
  kind and its place in the source; says which files it left out, and why.
- **Talks to:** the file system. When the person asks for the packages outside the project to be read
  too, it asks the `go` command for their list (ADR-006).

### History

- **Technology:** the `git` program.
- **Runs on:** a process the tool starts.
- **Responsibility:** how often each file changed, which files change together, and the reading of
  past revisions from the objects of git into a temporary copy that is removed, with nothing written
  in the repository.
- **Talks to:** `git`, by its command line.

### Model and balance

- **Technology:** Go, with no dependency.
- **Runs on:** the same process.
- **Responsibility:** the kinds of reference and their strength, the coupling of each pair of
  packages with its distance and its volatility, the balance score, the issues and the grade.
- **Talks to:** the configuration, `.coupling.toml`, read from the project.

### Outputs

- **Technology:** Go, `encoding/json` for the JSON.
- **Runs on:** the same process.
- **Responsibility:** the report and the summary in the terminal, the JSON, the output for AI agents,
  the gate for CI, and the jobs (hotspots, impact, trace, dependencies, history, baseline, and the
  review of a change).
- **Talks to:** the model and balance, from which every output takes the same findings.

### Web panel

- **Technology:** `net/http` and `embed` of the standard library for the server; a static frontend
  written anew for Go after the views of the original (HTML, CSS and ES modules, with no build
  step), under `internal/web/pages` and carried in the binary. The graph, when its view comes, keeps
  the one library of the original, Cytoscape, carried too. Nothing is loaded from another host
  (ADR-009).
- **Runs on:** the browser of who uses it, served from the local machine alone.
- **Responsibility:** the structure of the packages, the issues with their evidence and their source,
  the graph, the report, the impact of a change, where to start, and the timeline. It shows what the
  server gives and judges nothing.
- **Talks to:** the Go program, by HTTP and a JSON document written for it.

## External integrations

| Service | Purpose | How it connects |
|---------|---------|-----------------|
| `git` program | History, co-change and past revisions | Command line |
| GitHub Actions | The checks of each pull request and push | Workflow in `.github/workflows` |
| SonarQube Cloud | Static analysis and coverage of this repository | Scan step of the workflow, which sends the analysis itself; the automatic analysis of the service is off |
| GitHub Releases | The archives of a version, with their checksums and notes | The workflow of a release, on a version tag that the owner pushes (ADR-010) |
| GitHub Container Registry | The image of a version, `ghcr.io/br-arruda/golang-coupling` | The same workflow; nothing else pushes there |

## Diagram

```mermaid
flowchart TD
    user([Person, CI or AI agent]) --> cli[Command line]
    cli --> reading[Reading of the project]
    cli --> history[History]
    reading --> model[Model and balance]
    history --> model
    config[(.coupling.toml)] --> model
    model --> outputs[Outputs: terminal, JSON, AI, gate, jobs]
    model --> web[Web panel server]
    web --> browser([Browser])
    reading --> files[(Go source files)]
    history --> git[(git)]
```

## Recorded decisions

| Decision | Subject |
|----------|---------|
| [ADR-001](decisions/ADR-001-written-in-go.md) | The tool is written in Go, with cargo-coupling as the reference of behaviour |
| [ADR-002](decisions/ADR-002-command-layout-and-checks.md) | The command, the layout of the module and its checks |
| [ADR-003](decisions/ADR-003-unit-and-dimensions-in-go.md) | The unit of the analysis and the three dimensions in Go |
| [ADR-004](decisions/ADR-004-configuration-file.md) | The configuration file |
| [ADR-005](decisions/ADR-005-issues-and-thresholds-for-packages.md) | The issues and their thresholds when the unit is a package |
| [ADR-006](decisions/ADR-006-reading-a-go-project.md) | How a Go project is read: types from source, with nothing compiled |
| [ADR-007](decisions/ADR-007-strength-of-a-reference-in-go.md) | The strength of a reference in Go: what a package knows of another |
| [ADR-008](decisions/ADR-008-review-of-a-change.md) | The review of a change is told by declarations, and the design review of the original is not ported whole |
| [ADR-009](decisions/ADR-009-web-panel.md) | The web panel: pages of its own in the binary, after the views of the original, fed by a document of its own |
| [ADR-010](decisions/ADR-010-versions.md) | The versions of the port, what a change of the scoring means for one, and how one is published |
