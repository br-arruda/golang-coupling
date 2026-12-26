# Shared skills

The skills of this repository are in `.agents/skills/`. Codex reads that directory, and
`.claude/skills` is a relative link to it for Claude Code, so that both read the same files. They run
the command from this checkout, and are not meant to be installed elsewhere.

| Task | Skill |
|---|---|
| Run an analysis and interpret it | `analyze` |
| The grade, or a gate for a pipeline | `check-balance` |
| Which packages to look at first | `hotspots` |
| What one finding means | `explain-issue` |
| Review the boundaries of packages | `coupling-review` |
| The flags and the configuration | `golang-coupling` |
| The model behind the findings | `balanced-coupling`, which Claude Code offers to the agent and not as a command |
| A version | `release`: what to check before the tag, which only the owner pushes |

In Codex a skill is called by `$name`, and in Claude Code by `/name`: `$analyze ./internal` and
`/analyze ./internal` are the same work.

## Keeping them true

- A skill has only commands that run and statements that hold. When a flag, a text or a rule changes,
  search the skills for it, and run again each command of the skill that is changed.
- The rules of the project stay in one place: `AGENTS.md`, `docs/contract.md` and `docs/decisions/`.
  A skill points there and does not repeat them.
- One task for each skill, with the same `name` in its header and in its directory, and a
  `description` that tells it from its neighbours. What is long goes to a file beside `SKILL.md`,
  linked where it is needed.
- Do not add `allowed-tools`: in Claude Code it approves tools beforehand, and does not restrict the
  skill to them.
- When in doubt, remove: a skill that is missing costs less than one that is wrong.
