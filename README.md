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

It can be used in two ways:

- **Persistent instructions**: maintain repository-level files such as
  `AGENTS.md`, `CLAUDE.md` and `.github/copilot-instructions.md`.
- **Context on demand**: print the projection of ADRs that the caller, a person
  or an agent, has selected.

The tool selects and copies sections of your ADRs. It does not summarise,
paraphrase or infer anything, and it uses no language model. It is a single
offline binary that does not depend on a build system.

## Experimental findings

**Question.** Does the [Architecture Context Skill](#architecture-context-skill),
backed by this CLI, help a coding agent follow ADRs more reliably than one
sentence in `CLAUDE.md` that points to the ADRs?

**Setup.** Claude Code 2.1.353 (headless, Sonnet 5.5) worked on a synthetic Go
service with 15 short MADR ADRs. Each of five tasks had one trap: a superseded,
rejected or partially superseded decision, or a constraint stated only under
`## Constraints`. Each task ran three times per variant; black-box tests checked
the result.

| | Sentence only | Sentence and skill |
|---|---|---|
| Runs that followed the current ADRs | 14 of 15 | 15 of 15 |
| Runs that used the skill or the CLI | – | 6 of 15 |
| Cost per run, median | $0.104 | $0.095 |
| Duration per run, median | 31 s | 27 s |

**Observations.** The one violation (a log entry with the customer's delivery
country) occurred without the skill, in a task where no run with the skill used
it either. The agents used the skill or the CLI only in the tasks about events
and APIs; for logging, identifiers and prices they read the ADR files directly.

**Interpretation.** Under these conditions the skill showed no clear benefit. With
15 runs per variant the results show neither a significant difference nor
equivalence.

**Not tested.** Generated instruction files (`generate`, `check`), large or poorly
named ADR collections, long ADRs, ADRs in other repositories, other agents and
other models. The ADRs, tasks and checks were designed within this project, not
independently. Details, raw data and scripts are in the
[experiment report](reports/agent-experiment/README.md).

## Start simple

Before adding any tooling, add one sentence to `AGENTS.md` or `CLAUDE.md`. The
experiment used this sentence, in `CLAUDE.md`:

```markdown
Before changing the architecture, read the relevant ADRs in `docs/decisions`.
```

Consider this tool only for a problem that the sentence does not solve. The
following are possible uses, not measured benefits:

- a collection too large or too long to read in full, where a
  [view](#views) selects fewer sections;
- the need for reproducible output that leaves out proposed, rejected and
  superseded decisions by their status field;
- decisions copied into instruction files, where `check` detects copies that
  have drifted from their ADRs in CI;
- several agents that need different sections of the same ADRs.

## Responsibilities

| Task | Who does it |
|---|---|
| Identify the ADRs relevant to a task | the agent or a person; the CLI does not search or rank |
| Decide whether an ADR still applies | the CLI only classifies the `status` field and by default excludes proposed, rejected, deprecated and superseded ADRs; it does not follow supersession links or interpret scope and exceptions |
| Select sections | the CLI, according to the view the caller chooses |
| Project the contents | the CLI: verbatim and deterministic |
| Enforce architectural constraints | neither: tests, static analysis and review |

Generated instructions give agents architectural **context**. They are not
mechanical enforcement and not a security boundary. See
[Guarantees and limitations](docs/concepts/guarantees.md) for the details.

## Key features

- **Deterministic and offline**: identical input gives identical output; no
  network access, telemetry or LLM calls.
- **Views** select different sections of the same ADRs for different agents.
- **Drift detection**: `check` fails in CI when instruction files are stale.
- **Protected files**: source ADRs are never modified, and manually maintained
  instructions are never silently overwritten.

## Installation

With Go 1.26 or newer:

```sh
go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
```

See [Installation](docs/guides/installation.md) for other options.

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

`-` reads standard input; `--format json` or `yaml` gives structured output.
See the [CLI reference](docs/reference/cli.md).

## Views

Different agents may need different sections, for example the rationale for
planning, patterns and anti-patterns for implementation. A **view** defines *what* is projected; a **target** defines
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

Every named view keeps the decision, consequences and constraints. Views are
optional: without them, the built-in `legacy` view delivers the decision,
consequences and confirmation. `implementation` is an example name, not a
built-in view. See [Views](docs/guides/views.md) for the details.

## Architecture Context Skill

The repository includes an [Agent Skill](skills/architecture-context/SKILL.md)
that describes a workflow for a coding agent: find the ADRs relevant to its
task, choose a view, and retrieve only those sections with the CLI. The agent
makes these choices; the CLI only projects what it is given. The intent is to
keep unrelated decisions out of the context window. In the
[experiment](#experimental-findings) this had no measurable effect; agents
invoked the skill in 4 and used the CLI in 6 of 15 runs. See the
[skill guide](docs/guides/architecture-context-skill.md) for installation and
configuration.

## Documentation

The [documentation index](docs/README.md) lists all guides, references and
concepts by task, for example [CI/CD integration](docs/guides/ci-cd.md),
[Configuration](docs/reference/configuration.md),
[Input formats](docs/reference/input-formats.md) and
[Compatibility with the Maven plugin](docs/concepts/maven-compatibility.md).
To build and test the tool, see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache License 2.0, see [LICENSE](LICENSE). The fixtures in `testdata/reference`
are copied from adr-instructions-maven-plugin (Apache-2.0). See
[testdata/reference/NOTICE.md](testdata/reference/NOTICE.md). The files in
`testdata/yadr/upstream` are copied from adr/yadr (MIT OR CC0-1.0). See
[testdata/yadr/upstream/NOTICE.md](testdata/yadr/upstream/NOTICE.md).
