# Documentation

The [project README](../README.md) gives an overview and a quick start. Each
topic below has one authoritative document; other documents link to it.

## Guides

| I want to | Read |
|---|---|
| install the CLI or build it from source | [Installation](guides/installation.md) |
| give different agents different sections of the same ADRs | [Views](guides/views.md) |
| let an agent retrieve the decisions for its current task | [Architecture Context Skill](guides/architecture-context-skill.md) |
| validate ADRs and detect stale instruction files in CI | [CI/CD integration](guides/ci-cd.md) |

## Reference

| I want to look up | Read |
|---|---|
| commands, examples, standard streams and exit codes | [CLI reference](reference/cli.md) |
| how MADR and YADR are parsed, and which statuses are included | [Input formats](reference/input-formats.md) |
| the generated Markdown and the JSON and YAML fields | [Output formats](reference/output-formats.md) |
| configuration keys, flags, defaults, precedence and file patterns | [Configuration](reference/configuration.md) |
| the meaning of a diagnostic code, or the difference from madrlint | [Validation and diagnostics](reference/diagnostics.md) |
| targets, line warnings, and how existing files are protected | [Instruction files](reference/instruction-files.md) |

Section identifiers, view resolution and the output of named views are
specified in [Views](guides/views.md).

## Concepts

| I want to understand | Read |
|---|---|
| the design principles and how ADRs, views and targets relate | [Architecture](concepts/architecture.md) |
| security, filesystem and determinism guarantees, and known limitations | [Guarantees and limitations](concepts/guarantees.md) |
| what is compatible with the Maven plugin and what differs | [Compatibility with the Maven plugin](concepts/maven-compatibility.md) |

## Examples

- [`examples/views`](examples/views): a MADR document with all extension
  sections and a [configuration](examples/views/.adr-instructions.yaml) with
  views and target bindings
- [`examples/yadr`](examples/yadr): a YADR document and its
  [configuration](examples/yadr/.adr-instructions.yaml)

To work on the tool itself, see [Contributing](../CONTRIBUTING.md).
