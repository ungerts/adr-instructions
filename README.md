# adr-instructions

`adr-instructions` is a command-line tool that turns Architecture Decision
Records in Markdown ([MADR](https://adr.github.io/madr/)) or YAML
([YADR](https://github.com/adr/yadr)) into concise, deterministic architecture
instructions for AI coding agents.

> Architecture Decision Records are the single source of truth. Agent
> instructions are deterministic projections of those decisions.

> [!IMPORTANT]
> This is an exploratory project. Its goal is to find out how the information in
> ADRs can be made available to coding agents. It is not suitable for production
> use.
>
> The tool was created with the help of AI. This concerns its development only:
> the tool itself uses no language model.

There are two complementary ways to use it:

- **Persistent instructions**: maintain repository-level files such as
  `AGENTS.md`, `CLAUDE.md` and `.github/copilot-instructions.md`.
- **Context on demand**: print the decisions relevant to a task to stdout, for
  an agent or a pipeline.

The tool selects and copies sections of your ADRs. It does not summarise,
paraphrase or infer anything, and it uses no language model. It is a single
offline binary that does not depend on a build system.

## Key features

- **Deterministic**: identical input and configuration give identical output.
- **Offline**: no network access, no telemetry, no LLM calls.
- **Views**: deliver different sections of the same ADRs to different agents.
- **Drift detection**: `check` fails in CI when instruction files are stale.
- **Protected files**: source ADRs are never modified, and manually maintained
  instructions are never silently overwritten.
- **Composable**: Markdown, JSON or YAML on stdout, diagnostics on stderr.

Generated instructions give agents architectural **context**. They are not
mechanical enforcement and not a security boundary. Keep enforcing
architectural constraints with tests, static analysis and architecture
verification tools. See [Guarantees and limitations](docs/concepts/guarantees.md)
for the details.

## Installation

With Go 1.26 or newer:

```sh
go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
```

See [Installation](docs/guides/installation.md) for building from a clone and
for release archives.

## Quick start

Save this ADR as `docs/decisions/0001-use-postgresql.md`:

```markdown
---
status: accepted
---

# Use PostgreSQL

## Context and Problem Statement

Orders need transactions and relational queries.

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Database migrations must be version controlled.

## Patterns

- Access the database through repository classes.
```

See what an agent will see:

```sh
adr-instructions extract docs/decisions/0001-use-postgresql.md
```

```markdown
### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`

#### Decision

Chosen option: PostgreSQL.

#### Consequences

- Database migrations must be version controlled.
```

Validate all ADRs, preview the changes, then write the instruction files:

```sh
adr-instructions validate --fail-on-warnings
adr-instructions generate --target agents-md --target claude-code --dry-run
adr-instructions generate --target agents-md --target claude-code
```

In CI, fail with exit code 2 when the files are out of date:

```sh
adr-instructions check --target agents-md --target claude-code
```

## Commands

| Command | Purpose |
|---|---|
| `extract <file\|->` | print the projection of one ADR |
| `validate [file\|-]` | report problems in ADRs |
| `generate` | write the instruction files, or print all decisions with `--output -` |
| `check` | report instruction files that `generate` would change |
| `views list` | list the available views |

`-` reads an ADR from standard input, and `--format json` or `yaml` gives
structured output. The [CLI reference](docs/reference/cli.md) has more examples.

## Views

A planning agent needs the rationale, an implementation agent needs patterns
and anti-patterns. A **view** defines *what* is projected; a **target** defines
*where* it is delivered. Any target can receive any view:

```yaml
# .adr-instructions.yaml
targets: [agents-md, claude-code]
views:
  implementation:
    description: Instructions for code changes
    includeSections: [patterns, antiPatterns, agentGuidance]
targetViews:
  claude-code: implementation
```

Here `CLAUDE.md` additionally contains the patterns of the ADR above, while
`AGENTS.md` stays unchanged. The same view is available on demand with
`adr-instructions extract <file> --view implementation`.

- Every named view keeps the decision, consequences and constraints.
- Views are optional. Without view configuration, the built-in `legacy` view
  delivers the decision, consequences and confirmation.
- `implementation` is an example, not a built-in view. Define the views that
  your agents need.

See [Views](docs/guides/views.md) for section identifiers, view selection and
output.

## Architecture Context Skill

The repository includes an [Agent Skill](skills/architecture-context/SKILL.md)
that teaches a coding agent to find the ADRs relevant to its task, choose a
view and retrieve only that context. Instruction files provide an always present
baseline; the skill adds details on demand and keeps unrelated decisions out of
the context window. See the
[skill guide](docs/guides/architecture-context-skill.md) for installation and
configuration.

## Documentation

- [CI/CD integration](docs/guides/ci-cd.md): GitHub Actions, diffs and the JSON
  drift report
- [Configuration](docs/reference/configuration.md): keys, flags, defaults and
  precedence
- [Input formats](docs/reference/input-formats.md): supported MADR and YADR,
  status handling
- [Output formats](docs/reference/output-formats.md): Markdown, JSON and YAML
- [Diagnostics](docs/reference/diagnostics.md): every code, and how validation
  relates to madrlint
- [Instruction files](docs/reference/instruction-files.md): targets, managed
  sections and overwrite protection
- [Architecture](docs/concepts/architecture.md): design principles and overview
- [Maven plugin](docs/concepts/maven-compatibility.md): relationship to
  adr-instructions-maven-plugin, compatibility and differences

The [documentation index](docs/README.md) lists all documents by task.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for building, testing and the repository
layout.

## License

Apache License 2.0, see [LICENSE](LICENSE). The fixtures in `testdata/reference`
are copied from adr-instructions-maven-plugin (Apache-2.0). See
[testdata/reference/NOTICE.md](testdata/reference/NOTICE.md). The files in
`testdata/yadr/upstream` are copied from adr/yadr (MIT OR CC0-1.0). See
[testdata/yadr/upstream/NOTICE.md](testdata/yadr/upstream/NOTICE.md).
