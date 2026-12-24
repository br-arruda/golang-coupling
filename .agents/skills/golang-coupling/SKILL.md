---
name: golang-coupling
description: Explain the flags of the golang-coupling command and its .coupling.toml. Use for questions about the command or its configuration; use analyze to run and interpret a report.
---

# The command

Answer with the smallest example that serves the question. The help is the reference of every flag,
with what each goes with and what it refuses:

```bash
go run ./cmd/golang-coupling --help
```

- [commands.md](commands.md) has an example of each output, and the configuration.
- [analyze](../analyze/SKILL.md) runs an analysis and interprets it.

Run it from the root of this repository; another project is the path given to it. The path is a
directory in a Go module, or with modules below it.

When the help does not settle a question about the configuration, read
[ADR-004](../../../docs/decisions/ADR-004-configuration-file.md) and the
[.coupling.toml](../../../.coupling.toml) of this repository, an example with its reasons. A subdomain
says how much the business is expected to change, and is never changed to hide a finding.
