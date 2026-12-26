# Project contract

> Active rules every agent must follow.

## Business

- **Never change a detector, a threshold or a classification so that a project reaches a grade;
  change one only when its finding is wrong for every project, and write the evidence in the decision
  that covers it.**
  _Source: owner's decision 2026-12-23 (vision, constraints); `.claude/rules/grading-integrity.md`_
- **Give the same findings, severities and grade in every output (terminal, JSON, web): one detector
  decides, and no output computes a score of its own.**
  _Source: `.claude/rules/grading-integrity.md`_
- **Say in every report what was not analyzed, so that a missing input is never read as "no
  problem".**
  _Source: vision (goals); `.claude/rules/grading-integrity.md`_
- **Score a classified package with its essential volatility, the one of its subdomain; churn from the
  git history alone never raises a severity where a classification exists.**
  _Source: `.claude/rules/grading-integrity.md`_
- **Treat what changed together in git as evidence of history only: it never sets a strength, a
  volatility or a balance.**
  _Source: `.claude/rules/grading-integrity.md`_
- **Give a reference its strength by its kind alone, as ADR-007 lists them; what the syntax of Go does
  not show is declared in the report, never guessed.**
  _Source: ADR-007_
- **Never read a volatility that is not known as Low: a strong coupling to a far package scores as if
  it were High, a finding has the severity of its worst case, the grade is no A, and the report says
  what was not known.**
  _Source: ADR-003, ADR-005; `.claude/rules/grading-integrity.md` (no grade raised by turning the
  history off)_

## Infra

- **Never push a tag of the original (`v0.5.0` and earlier) to this repository, and never create,
  move, delete or push a version tag: the owner alone tags a release. Push a branch by its name,
  never with `--tags`.**
  _Source: finding of story 3 on 2026-12-23: `go install ...@latest` would resolve to `v0.5.0`, which
  holds no Go command; ADR-010_

## Integrations

## Architecture

- **Write the tool in Go, under `cmd/golang-coupling` and `internal/`; read the Rust original only
  from the history (`git show e0ec005:<path>`), and never bring it back to the tree, build it or
  test it.**
  _Source: ADR-001, ADR-002_

## Convention

- **Write code, comments, commits and documentation in English.**
  _Source: the language of the records of the project_
- **Write a commit as a Conventional Commit whose description states the intent, and name the item it
  belongs to in a trailer `Refs: xp-<number>`, in the last block of the message, with no empty line
  between it and the other trailers.**
  _Source: ADR-002; review of the first stories on 2026-12-24, where an empty line kept git from
  reading the trailer_

## Quality

- **Make every output deterministic: the same project, configuration and history give the same bytes,
  whatever the order of the files, the number of threads, the system of the machine and the place of
  the checkout.**
  _Source: ADR-001 (parity with the original, which tests the independence of the order of the
  input); ADR-004 and ADR-006_
- **Hand over a change only with `mise run check` passing: formatting, vet, lint and tests.**
  _Source: ADR-002_
- **Make every screen respect `docs/ux-contract.md`, and call none ready before the `frontend-critic`
  agent answers APPROVED for it.**
  _Source: the usability skill of the owner, which asks for this rule in a project that has an
  interface; ADR-009_

## Security

- **Never add to git the copy of the book "Balancing Coupling in Software Design" that is under
  `docs/`, nor any PDF, and quote the book by a sentence at most: it is a private reading copy and
  the repository is public.**
  _Source: owner's decision 2026-12-24_
- **As an agent, remove, move and overwrite nothing outside your own worktree and a scratch directory
  that you made yourself with `mktemp -d`; for anything else, ask the navigator, with the exact path
  and the reason. In a shell, write absolute paths, check the variable of a scratch directory before
  you remove it, let no command go on after a `cd` that failed, and remove or copy to no path that
  has `..`.**
  _Source: owner's decision 2026-12-25, after the agent that joins the branches ran `rm -rf` on a
  path beside the checkout when a `cd` had failed; no directory was there, and nothing was lost_

## Revoked
