# adr-instructions

`adr-instructions` is a command-line tool that turns Architecture Decision
Records in Markdown ([MADR](https://adr.github.io/madr/)) or YAML
([YADR](https://github.com/adr/yadr)) into concise, deterministic architecture
instructions for AI coding agents.

> Architecture Decision Records are the single source of truth for
> architectural decisions. Agent instructions are deterministic projections of
> those decisions.

It maintains repository-level instruction files (`AGENTS.md`, `CLAUDE.md`,
`.github/copilot-instructions.md`) and also provides architecture context on
demand through standard streams:

```sh
cat docs/decisions/0001.md | adr-instructions extract -
adr-instructions generate --output -
adr-instructions extract docs/decisions/0001.md --format json | jq '.decision'
```

Optional, configurable [views](#views) deliver different sections of the same
ADRs to different agents, for example patterns and anti-patterns to an
implementation agent and rationale to a planning agent. Without view
configuration the output is exactly the original projection.

Generated instructions give agents architectural **context**. They are not
mechanical enforcement and not a security boundary. Keep enforcing
architectural constraints with tests, static analysis and architecture
verification tools.

## Contents

- [Relationship to the Maven plugin](#relationship-to-the-maven-plugin)
- [Design principles](#design-principles)
- [Architecture overview](#architecture-overview)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Commands](#commands)
- [Input formats](#input-formats)
- [Supported MADR format](#supported-madr-format)
- [Supported YADR format](#supported-yadr-format)
- [Status handling](#status-handling)
- [Validation and diagnostics](#validation-and-diagnostics)
- [Generated Markdown](#generated-markdown)
- [JSON output](#json-output)
- [YAML output](#yaml-output)
- [Views](#views)
- [Targets](#targets)
- [Managed sections](#managed-sections)
- [Standard streams](#standard-streams)
- [Architecture Context Skill](#architecture-context-skill)
- [Configuration](#configuration)
- [Exit codes](#exit-codes)
- [CI/CD integration](#cicd-integration)
- [Security and filesystem behaviour](#security-and-filesystem-behaviour)
- [Determinism guarantees](#determinism-guarantees)
- [Compatibility with the Maven plugin](#compatibility-with-the-maven-plugin)
- [Known limitations](#known-limitations)
- [Development](#development)
- [License](#license)

## Relationship to the Maven plugin

This tool is a standalone, build-system-independent counterpart of
[adr-instructions-maven-plugin](https://github.com/ungerts/adr-instructions-maven-plugin).
It follows the plugin's domain behaviour: section selection, status
classification, validation codes, managed-section markers, targets and line
thresholds. Differences are listed in
[Compatibility with the Maven plugin](#compatibility-with-the-maven-plugin).

## Design principles

- Deterministic, reproducible output: identical input bytes, source metadata
  and configuration produce identical output.
- Structural projection only. Selected MADR sections are copied verbatim, and
  YADR values are copied as decoded by YAML. There is no summarisation,
  paraphrasing, translation or inference.
- Independent concerns: input formats define how decisions are captured, views
  what is projected, output formats how it is represented, and targets where it
  is delivered.
- Offline: no network access, no telemetry, no language model, no API calls.
- First-class Unix pipelines: results go to stdout and diagnostics to stderr.
  `-` means standard input.
- Source ADRs are never modified. Manually maintained instructions are never
  silently overwritten.

## Architecture overview

```mermaid
flowchart TB
    adrs["MADR and YADR documents<br/>docs/decisions<br/>single source of truth"]

    subgraph model["Canonical model"]
        doc["Canonical ADR model<br/>parsed and validated once"]
    end

    subgraph views["Views: what is projected"]
        impl["Implementation view"]
        review["Review view"]
        verify["Verification view"]
    end

    subgraph delivery["Targets and streams: where it is delivered"]
        claude["CLAUDE.md"]
        reviewmd["review.md"]
        stdout["Markdown / JSON / YAML on stdout"]
    end

    adrs --> doc
    doc --> impl & review & verify
    impl -. example .-> claude
    review -. example .-> reviewmd
    verify -. example .-> stdout
```

Views define what architectural context is projected, while
targets define where it is delivered. A single ADR collection
can serve multiple agents through independently configurable,
deterministic projections.

The view names and the dashed mappings are examples. Views are defined in the
configuration, and any view can be bound to any target (`targetViews`) or
selected with `--view` on the command line. Every view keeps the decision,
consequences and constraints; see [Views](#views) and [Targets](#targets).

## Installation

With Go 1.26 or newer:

```sh
go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
```

The entry point lives in `cmd/adr-instructions`, so a bare `go install .` at
the repository root does not build the CLI. From a clone, use:

```sh
go install ./cmd/adr-instructions
# or
go build -o adr-instructions ./cmd/adr-instructions
```

Release archives for Linux, macOS and Windows (amd64 and arm64) are built with
GoReleaser when a `v*` tag is pushed.

## Quick start

```sh
# Inspect what an agent will see for one decision
adr-instructions extract docs/decisions/0001-use-postgresql.md

# Validate all ADRs in docs/decisions
adr-instructions validate --fail-on-warnings

# Preview changes, then write AGENTS.md and CLAUDE.md
adr-instructions generate --target agents-md --target claude-code --dry-run
adr-instructions generate --target agents-md --target claude-code

# In CI: fail when instruction files are out of date
adr-instructions check --target agents-md --target claude-code
```

## Commands

| Command | Reads | Writes stdout | Modifies files |
|---|---|---|---|
| `extract <file\|->` | one ADR file or stdin | projection (Markdown, JSON or YAML) | never |
| `validate [file\|-]` | ADR directory, one file, or stdin | nothing (diagnostics on stderr) | never |
| `generate` | ADR directory or stdin (`--source -`) | dry-run report only | instruction files (not with `--dry-run` or `--output -`) |
| `generate --output -` | ADR directory or stdin | canonical instructions (Markdown, JSON or YAML) | never |
| `check` | ADR directory and instruction files | JSON report with `--format json`, otherwise nothing (report on stderr) | never |
| `views list` | configuration only | available views (text, JSON or YAML) | never |

How they differ:

- **`extract`** projects one document. It is read-only, prints to stdout and
  applies status filtering. An excluded ADR gives empty output (Markdown) or
  `null` (JSON and YAML) with exit code 0.
- **`generate`** writes the configured instruction files. It replaces only the
  managed section and skips files whose content would not change.
- **`generate --output -`** prints the canonical instruction body (or a JSON or
  YAML collection) to stdout. It does not read, create or modify any file other than
  the ADRs it reads. It emits no markers or target headers and ignores
  configured targets. `--target`, `--dry-run`, `--write-mode`,
  `--initialize-managed-section` and `--overwrite-existing-file` are rejected
  in this mode.
- **`generate --dry-run`** runs the full file pipeline. That includes reading
  and validating existing instruction files and their managed sections. It then
  prints `would create`, `would update` or `unchanged` for each target to
  stdout and modifies nothing.
- **`check`** computes what `generate` would write and compares it byte for
  byte with the instruction files. It exits 2 on drift. `--format json` prints
  a machine-readable report to stdout.
- **`validate`** reports diagnostics for source ADRs only. It never looks at
  instruction files.
- **`views list`** shows which views can be passed to `--view` (see
  [Discovering views](#discovering-views)). It reads no ADRs, so it works without
  an ADR directory.

Global flag: `--diagnostics-format text|json|github` selects the diagnostics
format on stderr (see [Validation and diagnostics](#validation-and-diagnostics)).

`extract`, `generate`, `check` and `validate` accept `--view <id>` to select
which ADR sections are delivered (see [Views](#views)), and
`--input-format madr|yadr` to select how ADRs are parsed (see
[Input formats](#input-formats)). `--format` selects the output format.

`--help` on every command lists its flags and examples. Shell completion
scripts are available with `adr-instructions completion <shell>`.

### Examples

```sh
# Single ADR extraction
adr-instructions extract docs/decisions/0001.md

# Extraction from stdin
cat docs/decisions/0001.md | adr-instructions extract -

# Extraction from Git history
git show HEAD:docs/decisions/0001.md \
  | adr-instructions extract -

# JSON processing
adr-instructions extract docs/decisions/0001.md \
  --format json \
  | jq '.decision'

# YAML output, from either input format
adr-instructions extract docs/decisions/0001.md --format yaml
adr-instructions extract docs/decisions/0002.yaml --view implementation --format yaml
adr-instructions generate --output - --format yaml

# YADR from stdin
cat docs/decisions/0002.yaml | adr-instructions extract - --input-format yadr

# Source metadata for stdin
cat docs/decisions/0001.md \
  | adr-instructions extract - \
      --source-name docs/decisions/0001.md

# Generate canonical architecture context
adr-instructions generate --output -

# Save canonical architecture context
adr-instructions generate --output - > architecture.md

# Canonical context as JSON
adr-instructions generate --output - --format json | jq '.decisions[].title'

# Canonical context for a single ADR from stdin
cat docs/decisions/0001.md | adr-instructions generate --source - --output -

# Generate instructions for coding agents
adr-instructions generate \
  --target agents-md \
  --target claude-code

# Custom output path for one target
adr-instructions generate --target agents-md --output docs/AGENTS.md

# Validate architecture documentation
adr-instructions validate --fail-on-warnings

# Check instruction drift in CI
adr-instructions check

# Machine-readable drift report
adr-instructions check --format json | jq '.targets[] | select(.state != "up-to-date")'

# Annotate pull requests in GitHub Actions
adr-instructions validate --diagnostics-format github

# Output in the exact format of the Maven plugin
adr-instructions generate --compat maven

# Preview changes
adr-instructions generate --dry-run

# Role-specific views (see Views)
adr-instructions views list
adr-instructions extract docs/decisions/0001.md --view implementation
adr-instructions generate --output - --view review --format json | jq '.decisions[]'
adr-instructions validate --view architecture
```

## Input formats

| Format | Documents | Files |
|---|---|---|
| `madr` (default) | [MADR](#supported-madr-format), Markdown | `*.md` |
| `yadr` | [YADR](#supported-yadr-format), YAML | `*.yaml`, `*.yml` |

Both formats are parsed into the same canonical model. Status handling, views,
validation, targets and managed sections work the same for both. `inputFormats`
in the configuration enables formats; `--input-format` (repeatable) replaces
that list.

| Input | Format |
|---|---|
| directory, one format enabled | that format for every selected file |
| directory, both enabled | `.yaml` and `.yml` (any case) are YADR, all other files MADR |
| file argument | `--input-format` if given, else by extension as above |
| standard input | the only enabled format; with both enabled, `--input-format` is required |

- Only `madr` is enabled by default, so YAML files in an ADR directory are not
  read unless YADR is enabled. The default `include` and `exclude` patterns
  follow the enabled formats (see [Configuration](#configuration)). Configured
  patterns are used as they are: with `include: ["**/*.md"]`, add
  `"**/*.yaml"` when you enable YADR.
- The format is never guessed from the content or from `--source-name`.
- In a mixed collection, ADRs are ordered by path, whatever their format.

```yaml
# .adr-instructions.yaml of a mixed collection
inputFormats: [madr, yadr]
```

## Supported MADR format

MADR 4.x documents with optional YAML frontmatter:

```markdown
---
status: accepted
date: 2026-01-01
decision-makers: Architecture Team
---

# Use PostgreSQL

## Context and Problem Statement
...

## Decision Outcome

Chosen option: PostgreSQL.

### Consequences

- Database migrations must be version controlled.

### Confirmation

Database integration tests verify persistence behavior.

## Pros and Cons of the Options
...
```

Extracted information:

| Field | Source |
|---|---|
| Title | first H1 heading (its inline Markdown kept as written) |
| Status | `status` key of the YAML frontmatter |
| Date | `date` key of the YAML frontmatter, as written (optional) |
| Decision makers | `decision-makers` key: a scalar (one entry, kept as written) or a list of scalars (optional) |
| Decision | text of `## Decision Outcome` up to its first heading of level 1–3 |
| Consequences | `### Consequences` inside Decision Outcome, and the MADR 2.x parts `### Positive Consequences` / `### Negative Consequences` (see below) |
| Confirmation | `### Confirmation` inside Decision Outcome |
| Source | repository-relative path, or `--source-name` / `stdin` for standard input |

Date and decision makers appear in the JSON output, and in Markdown only with
`--show-metadata` / `showMetadata: true`.

The default (legacy) projection ignores everything else: Context and Problem
Statement, Decision Drivers, Considered Options, Pros and Cons, More
Information and unknown sections. Unknown `###` subsections of Decision
Outcome are ignored by default and reported (`unknown-subsection`); see
below. [Views](#views) can select the standard sections and optional
extension sections (`## Patterns`, `## Anti-Patterns`, `## Constraints`,
`## Agent Guidance`, `## Implementation References`); unknown sections are
never projected, but reported (`unknown-section`).

Parsing rules:

- Headings are found with a CommonMark parser (Goldmark). Only top-level
  headings are section boundaries. Headings inside fenced or indented code
  blocks, block quotes, lists and HTML blocks or comments are content. ATX and
  setext headings are both supported.
- Section names match case-insensitively after trimming and collapsing
  whitespace. Inline markup is ignored for matching, so `### *Consequences*`
  matches. Alternative names (for example in another language) can be
  configured with `sections` (see [Configuration](#configuration)); the
  generated headings stay `Decision`, `Consequences` and `Confirmation`.
- A section ends at the next heading of the same or a higher level. Headings of
  level 4–6 inside a selected section are kept as nested content.
- Content is sliced from the source document by line range, never re-rendered.
  Lists, code fences, tables, links, images, HTML comments and indentation are
  preserved. The only normalisation is: a leading UTF-8 BOM is removed, CRLF and
  CR become LF, and blank lines at the start and end of a section are removed.
- Relative links and images are copied unchanged. They are not rewritten for
  the location of the generated file, so a link such as `../diagrams/x.png` may
  not resolve from `AGENTS.md`. Each one in selected content is reported as a
  `relative-link` warning.
- A level-4 heading at the top level of selected content is reported as a
  `heading-level-conflict` warning, because it has the same level as the
  generated `#### Decision` headings. In an additional section selected by a
  view (which ends only at the next H1 or H2), a level-3 heading is reported
  too, because it has the level of the generated ADR titles. Each section and
  heading level is reported once, at the first heading, with the number of
  such headings. In Considered Options and Pros and Cons of the Options, where
  MADR puts one `###` heading per option, the finding is info, not a warning.
- Directives of Markdown tools in HTML comments are copied like any other
  content. Those that apply beyond the comment, for example
  `<!-- markdownlint-disable-file MD022 -->` at the end of an ADR, would then
  apply to the rest of the generated file, so they are reported as
  `tool-directive-in-content` warnings. Local forms such as
  `markdownlint-disable-next-line` are not reported. Move such a directive
  out of the selected sections, for example to the top of the ADR.
- A `Consequences` or `Confirmation` heading that is not a `###` inside
  Decision Outcome (for example `## Consequences` as a sibling section, or
  `#### Consequences` inside it) is reported as a `misplaced-subsection`
  warning. The message says where its content ends up: nowhere, or as part of
  the decision, Consequences or Confirmation.
- MADR 2.x splits the consequences into `### Positive Consequences` and
  `### Negative Consequences`. These **consequence parts** are recognised by
  default (configurable with `sections.consequenceParts`, `[]` disables them)
  and projected as Consequences, in document order. Each part keeps its
  original heading text under a generated `#####` heading, so `Good`/`Bad`
  stays visible; a `### Consequences` subsection that comes first is projected
  without one. Two parts of the same name are a `duplicate-subsection` error.
  A default part name that is also configured for another section is dropped,
  so existing `sections` configurations keep their meaning.
- Any other `###` subsection of Decision Outcome (for example
  `### Bibliography synchronization` in a long decision) is an **unknown
  subsection**. By default it is left out and reported as an
  `unknown-subsection` warning, so content is never lost silently. With
  `sections.decisionOutcomeSubsections: include`, unknown subsections are
  appended to the decision in document order, each under a generated `#####`
  heading with its original heading text.
- Any other H2 section with content is an **unknown section**. No view contains
  it, so it is reported as `unknown-section` info, whatever the view. Typical
  causes are a variant name such as `## Links`, which can be added to `sections`,
  and an option under Pros and Cons of the Options that starts with `##` instead
  of `###` and therefore ends that section. Names of Consequences, its parts and
  Confirmation are reported as `misplaced-subsection` instead, and a `## Status`
  section before Decision Outcome is covered by [Status handling](#status-handling).
- Generated `#####` headings are the only text the tool adds to a section;
  the heading text and all content are copied verbatim.
- If the first paragraph of Decision Outcome does not start with a
  chosen-option prefix (`Chosen option`, `Chosen alternative` or
  `Selected option`; configurable with `sections.chosenOption`), it is
  reported as `missing-chosen-option` info. Inline markup is ignored, so
  `**Chosen option**: …` matches.
- Frontmatter starts only when the first line is `---` and ends at the next `---`
  or `...` line. It is parsed as one YAML document; anything after that
  document is an error, not ignored. Extra properties are ignored. `status`,
  `date` and each decision maker must be a single line without control
  characters.
- A selected section that leaves a code fence or HTML block open is an
  `unclosed-block` error, because it would hide the generated content after it.
- Reference links (`[text][label]`) are copied unchanged. If the definition
  (`[label]: …`) is outside the selected sections, the link does not work in the
  output and is reported as `unresolved-reference`. A label that included ADRs
  define with different destinations is reported as `conflicting-reference`.

## Supported YADR format

YADR is the YAML port of MADR. The implementation follows the templates, JSON
schema and examples of [adr/yadr](https://github.com/adr/yadr) at revision
`9f50bb90bc51` (2026-05-18, after release 0.1.0):

```yaml
metadata:
  status: accepted
  date: 2026-01-01
  decision-makers: Architecture Team

title: Use a transactional outbox

considered-options:
- &outbox Transactional outbox
- &cdc Change data capture

decision-outcome:
  chosen-option:
    link: *outbox
    justification: It needs no new infrastructure.
  consequences:
    positive:
    - No lost events
    negative:
    - More tables
  confirmation: Integration tests stop the broker.

x-adr-instructions:            # extension of this tool, not part of YADR
  constraints:
  - Every event has a unique id.
```

| YADR field | Canonical section or field | Projected text |
|---|---|---|
| `title` (required) | title | as written, one line |
| `metadata.status`, `.date`, `.decision-makers` | status, date, decision makers | as written; `decision-makers` may be a text or a list. Other metadata (also `consulted` and `informed`) is ignored, as in MADR frontmatter |
| `context-and-problem-statement` | `context` | as written |
| `decision-drivers`, `considered-options` | `decisionDrivers`, `consideredOptions` | bullet list |
| `decision-outcome` (required) `.chosen-option` | `decision` | `Chosen option: <link>`, then `justification` as a separate paragraph |
| `decision-outcome.consequences` | `consequences` | `positive` (or `good`), `neutral`, `negative` (or `bad`), in this order, as bullet lists under `##### Positive Consequences`, `##### Neutral Consequences`, `##### Negative Consequences` |
| `decision-outcome.confirmation` or `confirmation` | `confirmation` | as written |
| `pros-and-cons-of-the-options` | `prosAndCons` | per option, in source order: `##### <option>`, `description`, and bullet lists under `###### Pros`, `###### Neutral`, `###### Cons` |
| `more-information` | `moreInformation` | as written |
| `x-adr-instructions.patterns`, `.anti-patterns`, `.constraints`, `.agent-guidance`, `.implementation-references` | the [extension sections](#section-identifiers) | a text as written, or a list as bullet list |

Mapping rules:

- Text is copied after YAML decoding. Line endings become LF and blank lines at
  the start and end are removed. The generated headings, `- ` markers,
  indentation of continuation lines and `Chosen option: ` are the only
  additions. YAML comments, quoting and key order are not preserved.
- If an option key in `pros-and-cons-of-the-options` is the anchor name of an
  entry in `considered-options`, as in the upstream template, the heading shows
  the title of that option; otherwise it shows the key.
- Aliases (`*outbox`) are resolved if they refer to a scalar value. Text that
  only looks like an alias, such as `"*outbox"` or `YAML (*yaml)`, is plain text
  and copied unchanged. A document may use at most 1000 aliases that expand to
  at most 1 MiB. Aliases to lists or mappings, cyclic aliases and merge keys
  (`<<`) are rejected.
- `x-adr-instructions` is this tool's own key for its extension sections. The
  upstream schema permits additional keys but does not define this one.
- `sections` in the configuration names Markdown headings and does not affect
  YADR.

Validation rules:

- The upstream schema, templates and examples disagree in places. This tool
  accepts every form they use: `good`/`bad` as well as `positive`/`negative`,
  `confirmation` at either position, and missing `neutral`, `consequences` or
  `decision-drivers`. Using both names of a field is an error.
- Only `title` and `decision-outcome` are required, like the H1 and
  `## Decision Outcome` in MADR. This is not a schema validation; run a JSON
  schema validator for full conformance.
- Absent fields, `null` and empty lists are equivalent in the projection. Where
  text is expected, numbers, booleans and dates are accepted as written.
- A file holds exactly one ADR. Duplicate keys, custom tags, control characters
  and multiple YAML documents are errors.
- Unknown fields are reported (`unknown-field`) and not projected, except under
  `metadata`, where they are ignored.

The other templates in the upstream repository (Y-Statements, Nygard) are not
supported. A complete example is in [`docs/examples/yadr`](docs/examples/yadr).

## Status handling

The status is read only from the frontmatter `status` key (case-insensitive key
match), or from `metadata.status` in YADR. YADR's `decided` is not a MADR
keyword and therefore unrecognised; to include such ADRs, configure
`acceptedStatuses: [accepted, decided]`. It is never inferred from the title, file name or prose.

An ADR whose status is elsewhere counts as one without status and is therefore
included by default. Two cases are reported as warnings, unless the status says
`accepted`: frontmatter that does not start on the first line
(`misplaced-frontmatter`), and a `Status: …` line or list item before the first
section, as in MADR 2.x, or a `## Status` section (`status-outside-frontmatter`).

Classification: the value is trimmed and lower-cased, and its first word
(delimited by whitespace or `,;:()`) is compared with the MADR keywords.
`superseded by ADR-0009` is *superseded*. `accepted-ish` or `not accepted`
are unrecognised. `supersede` is accepted as a synonym.

A qualifier `partially` or `partly` before the keyword is skipped:
`partially superseded by ADR-0084` is *superseded* and reported as
`qualified-status` info, which says whether the ADR is included. To include
such an ADR, add its full status value to `acceptedStatuses`; adding the class
(`superseded`) would include every superseded ADR.

A status such as `accepted, superseded by ADR-0009` is *accepted*, because its
first word counts. If an accepted status also contains the word `superseded`,
`deprecated` or `rejected`, the ADR is reported as `contradictory-status` and
shown with its `Status:` line. Add the full value to `acceptedStatuses` to
confirm it without the warning. `accepted; supersedes ADR-0045` is no
contradiction.

| Status | Default behaviour |
|---|---|
| `accepted` | included |
| missing or empty | included, `no-status` info (excluded with `missingStatus: exclude`) |
| `proposed`, `rejected`, `deprecated`, `superseded` | excluded |
| anything else | excluded, `unknown-status` warning |

- `--accepted-status` / `acceptedStatuses` replaces the list of accepted
  statuses. Each entry is compared, case-insensitively, with the full status
  value (for example `approved`) and with the status class (for example
  `superseded`). An included unrecognised status is reported as `custom-status`
  info.
- `--missing-status exclude` / `missingStatus: exclude` excludes ADRs
  without a status. Use it in repositories that set a status on every
  decision that is in force. `--include-non-accepted` takes precedence.
- `--include-non-accepted` / `includeNonAccepted` includes every ADR. A
  `Status:` line is then shown for every decision, and a note says that
  non-accepted decisions are not in force.
- In the default style, any included ADR whose status is contradictory, or
  present and not `accepted`, gets a visible `Status:` line, whatever the options. A proposed,
  rejected, deprecated or superseded decision never appears as an accepted one.
  With `--compat maven`, as in the plugin, the line is shown only with
  `includeNonAccepted`; a non-accepted status added to `acceptedStatuses` is
  then not visible.

## Validation and diagnostics

Diagnostics go to stderr, one per entry. The format is chosen with the global
flag `--diagnostics-format`:

| Format | Output |
|---|---|
| `text` (default) | `<severity>: <source>[:<line>]: <message> [<code>]`, with control characters escaped (for example `\x1b`) |
| `json` | JSON Lines: `{"severity":"warning","code":"…","source":"…","line":12,"message":"…"}` (`line` is 0 when unknown) |
| `github` | GitHub Actions workflow commands, for example `::warning file=docs/decisions/0001.md,line=12,title=relative-link::…`, shown as pull-request annotations (`info` becomes `::notice`). Values are escaped as GitHub requires. |

Status lines and summaries of `generate`, `check` and `validate` stay plain
text.

| Code | Severity | Meaning |
|---|---|---|
| `invalid-utf8` | error | document is not valid UTF-8 |
| `malformed-frontmatter` | error | unclosed frontmatter, invalid YAML, a non-mapping document, more than one YAML document, line breaks or control characters in a property the tool reads, a non-scalar or duplicated `status` or `date`, `decision-makers` that is not a scalar or a list of scalars |
| `malformed-yadr` | error | YADR: invalid YAML, not a mapping, more than one document, duplicate or non-scalar keys, merge keys, aliases that do not refer to a scalar, too many aliases |
| `invalid-field` | error | YADR: a field has the wrong type, an unsupported tag, control characters, or several lines where one is required |
| `conflicting-fields` | error | YADR: both names of a field are used, for example `good` and `positive` |
| `unclosed-block` | error | a section selected by the view, or any text in YADR, leaves a code fence or HTML block open, which would hide the generated content after it |
| `missing-h1` | error | no H1 title (also for empty input), or no `title` in YADR |
| `empty-h1` | error | H1 or YADR `title` without text |
| `missing-decision-outcome` | error | no `## Decision Outcome`, or no `decision-outcome` in YADR |
| `duplicate-decision-outcome` | error | more than one `## Decision Outcome` (ambiguous) |
| `duplicate-subsection` | error | more than one `### Consequences`, `### Confirmation` or consequence part of the same name in Decision Outcome |
| `duplicate-section` | error | an additional section selected by the view occurs more than once (ambiguous); not reported for unselected sections |
| `managed-marker-in-content` | error | the title, source name, status, date, decision makers or content selected by the view contain a managed-section marker |
| `empty-decision-outcome` | warning | included ADR whose Decision Outcome, Consequences and Confirmation are all empty |
| `relative-link` | warning | selected content of an included ADR contains a relative link or image, which is copied unchanged |
| `heading-level-conflict` | warning (info for `###` in `consideredOptions` and `prosAndCons`) | selected content of an included ADR contains a top-level `####` heading, or a `###` heading in a selected additional section; for YADR, any heading of level 1–4 in a text; one finding per section and level |
| `tool-directive-in-content` | warning | selected content of an included ADR contains an HTML-comment directive of a Markdown tool that applies beyond the comment (`markdownlint-disable-file`, `markdownlint-disable`/`-enable`, `-capture`/`-restore`, `-configure-file`, `prettier-ignore-start`/`-end`); copied unchanged, it would affect the rest of the generated file |
| `unresolved-reference` | warning | selected content of an included ADR uses a link reference whose definition is outside the selected sections; one finding per label |
| `misplaced-frontmatter` | warning | included ADR without status has a frontmatter block with a `status` that does not start on the first line and is ignored |
| `status-outside-frontmatter` | warning | included ADR without status states one other than `accepted` in its text, where it is ignored |
| `misplaced-subsection` | warning | included ADR has a `Consequences`, consequence-part or `Confirmation` heading that is not a `###` inside Decision Outcome |
| `unknown-subsection` | warning | included ADR has a `###` subsection of Decision Outcome that is neither Consequences, a consequence part nor Confirmation, and `sections.decisionOutcomeSubsections` is `ignore`; its content is not projected |
| `unknown-section` | info | included ADR has an H2 section with content that is not recognised, for example a misspelled one or an option heading at the wrong level; no view contains its content |
| `unknown-field` | warning | included YADR has a field that is not recognised, for example a misspelled one; its content is not projected |
| `unknown-status` | warning | unrecognised status, excluded |
| `contradictory-status` | warning | included ADR whose accepted status also says superseded, deprecated or rejected |
| `qualified-status` | info | status keyword preceded by `partially` or `partly`; classified by the keyword |
| `placeholder-title` | warning | included ADR whose H1 title is a template placeholder such as `{short title}`, usually a MADR template that is not excluded |
| `duplicate-identifier` | warning | several files share the leading digits of their file name |
| `duplicate-title` | warning | several ADRs share a title (case-insensitive) |
| `conflicting-reference` | warning | included ADRs define the same link reference with different destinations; in a combined file the first one applies to all |
| `line-threshold-exceeded` | warning | generated content exceeds a target's line threshold (`generate`, `check`) |
| `no-status` | info | included ADR without status. With more than five, the `text` and `github` formats report one summary instead; `json` keeps one entry per file |
| `missing-chosen-option` | info | Decision Outcome of an included ADR does not start with a chosen-option prefix, or `chosen-option.link` is missing in YADR |
| `custom-status` | info | unrecognised status included through `acceptedStatuses` or `--include-non-accepted` |
| `status-excluded` | info | `extract` only: the ADR is excluded by its status |
| `overlapping-copilot-instructions` | info | `github-copilot` and `agents-md` are both configured (`generate`, `check`) |
| `no-adrs-found` | info | no ADR matched and `--allow-empty` is set |
| `symlink-skipped`, `special-file-skipped` | info | a matching path was not a regular file |

Rules:

- Every document is checked and every diagnostic is reported. Processing does
  not stop at the first invalid ADR. Diagnostics appear in discovery order, with
  collection-level diagnostics last.
- Structural errors in excluded ADRs still fail the run. Duplicate checks
  include excluded ADRs, as in the reference plugin.
- Errors prevent output. With `--fail-on-warnings`, warnings do too. In both
  cases nothing is written to stdout and no file is modified.
- Target-dependent diagnostics (`line-threshold-exceeded`,
  `overlapping-copilot-instructions`) are only reported by `generate` (file
  mode) and `check`.
- Content diagnostics (`relative-link`, `heading-level-conflict`,
  `managed-marker-in-content`, `duplicate-section`, `unclosed-block`,
  `unresolved-reference`, `conflicting-reference`) refer to the content
  selected by the effective view. When targets use different views, the
  diagnostics of every view are reported before any file is written; a
  diagnostic already reported for one view is not repeated for another.
- No ADR files found is an error unless `--allow-empty` is set. A missing
  source directory is always an error.

### Scope and madrlint

Validation covers only what affects the projection: structure the tool reads,
content that changes meaning when copied, and collection-level ambiguity. It is
not a MADR template linter. For template and style conformance, run
[madrlint](https://github.com/adr/madrlint) alongside (see
[CI/CD integration](#cicd-integration)).

| madrlint rule | adr-instructions |
|---|---|
| MADR01 mandatory sections | `missing-h1`, `missing-decision-outcome`; other sections are not checked |
| MADR02 empty sections | `empty-decision-outcome` only |
| MADR03/04 chosen option and rationale | `missing-chosen-option` (info; the rationale is not checked) |
| MADR05/06 heading levels | `heading-level-conflict` for selected content only |
| MADR07 Consequences/Confirmation inside Decision Outcome | `misplaced-subsection` |
| MADR08 section order | not checked |
| MADR11 reachable web links | not checked (the tool works offline) |
| MADR12 valid local links | `relative-link` (reported because they are copied unchanged; existence is not checked) |
| MADR21 front matter | `malformed-frontmatter` for invalid YAML and the properties the tool reads; no yamllint style rules |
| MADR31 list style | not checked |
| MADR41/43 numbering | `duplicate-identifier`; gaps and start number are not checked |
| MADR42/44 directory contents, file names | not checked (see `include` and `exclude`) |

## Generated Markdown

```markdown
## Architecture Decisions

Follow the accepted architecture decisions below when modifying this repository.

Do not silently introduce an implementation that contradicts an accepted
architecture decision.

If a task requires changing an architecture decision, update the corresponding
ADR instead of editing these generated instructions. The ADR files are the
source of truth.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`

#### Decision

Chosen option: PostgreSQL.

#### Consequences

- Database migrations must be version controlled.

#### Confirmation

Database integration tests verify persistence behavior.

---

### Next decision
...
```

- ADRs are ordered by their path relative to the source directory. Empty
  sections are omitted. Decisions are separated by `---`.
- The source and status are rendered as inline code spans with a fence longer
  than any backtick run inside, so Markdown-sensitive file names are safe.
- Selected content is inserted verbatim. Heading levels inside it are not
  shifted, so a `####` heading in a decision appears at the same level as the
  generated `#### Decision` heading.
- If no ADR is included, the body says so in one line.
- With `--show-metadata`, `` Date: `…` `` and `` Decision makers: `A`, `B` ``
  lines follow the Source/Status lines when the frontmatter provides them.
- The body is identical for every target and for `generate --output -`. Only
  the file wrapper differs.
- `--compat maven` / `compatibility: maven` renders the format of the Maven
  plugin instead: its generated marker and header sentence, a plain
  `Status: proposed` line only with `includeNonAccepted`, and no explanatory
  notes. Parsing and validation are unchanged. Managed sections generated this
  way are byte-identical to the plugin's output for its reference fixtures.

## JSON output

`extract --format json` prints one object, or `null` for an excluded ADR:

```json
{
  "title": "Use PostgreSQL",
  "status": "accepted",
  "source": "docs/decisions/0001.md",
  "date": "2026-01-01",
  "decisionMakers": ["Architecture Team"],
  "decision": "Chosen option: PostgreSQL.",
  "consequences": "- Database migrations must be version controlled.",
  "confirmation": "Database integration tests verify persistence behavior."
}
```

`generate --output - --format json` prints the selected ADRs in order:

```json
{ "decisions": [ { "title": "...", "status": "...", ... } ] }
```

- All fields are always present. A missing status, date or section is `""`;
  missing decision makers are `[]`. An empty collection is `{"decisions": []}`.
- `status` is the original frontmatter value. Section values are the same
  Markdown as in the Markdown output.
- The output is indented with two spaces, ends with a newline and is valid
  UTF-8. HTML characters are not escaped. It contains no diagnostics,
  timestamps or absolute paths.
- Compatibility: fields may be added in the future. Existing fields will not be
  renamed or change meaning within a major version.
- With a named view, each decision additionally carries `view`,
  `selectedSections` and `sections` (see [Views](#views)). The legacy view
  produces exactly the format above.

## YAML output

`--format yaml` is available wherever `--format json` prints a projection:
`extract` and `generate --output -`. It is derived from the JSON output, so it
has the same fields, values, order and empty results (`null` for an excluded
ADR, `decisions: []` for an empty collection):

```yaml
title: "Use PostgreSQL"
status: "accepted"
source: "docs/decisions/0001.md"
date: "2026-01-01"
decisionMakers:
  - "Architecture Team"
decision: "Chosen option: PostgreSQL."
consequences: |-
  - Database migrations must be version controlled.
  - Backups are tested.
confirmation: ""
```

- One-line strings are double-quoted, so no YAML parser reads `no` or a date as
  another type. Multi-line strings are literal blocks, or double-quoted when a
  literal block could not represent them exactly or they contain U+0085, U+2028
  or U+2029, which YAML versions read differently.
- YAML output is a serialization of the **projection**. It is not a YADR
  document and cannot be read back as input; this tool does not convert between
  MADR and YADR.
- Generated instruction files are always Markdown, and the report of
  `check --format json` has no YAML variant.

## Views

Different agents in a software development lifecycle need different parts of
an architecture decision. A planning agent needs the rationale and the
considered options, an implementation agent needs patterns and anti-patterns,
a review agent needs anti-patterns and verification criteria, and a testing
agent needs the confirmation criteria. A **view** is a named, declarative
projection that selects which recognised ADR sections are delivered.

- **MADR** documents are the single source of truth. Views never add, change
  or summarise content; selected sections are copied verbatim.
- A **view** decides *what* is delivered.
- A **target** decides *where* it is delivered (`claude-code` is a target,
  `implementation` is a view). Views and targets are independent: any target
  can receive any view.

Views are opt-in. Without view configuration every command behaves exactly as
before, byte for byte. There is no fixed role model: define the views your
agents and workflows need.

### Section identifiers

Views select sections by stable, language-independent identifiers. The
heading names that identify a section in a document are configured separately
with `sections` (see [Configuration](#configuration)).

| Identifier | Default heading | Kind |
|---|---|---|
| `context` | `## Context and Problem Statement` | MADR, background |
| `decisionDrivers` | `## Decision Drivers` | MADR, background |
| `consideredOptions` | `## Considered Options` | MADR, background (not approved) |
| `decision` | `## Decision Outcome` (its lead text) | MADR, always selected |
| `consequences` | `### Consequences` inside Decision Outcome | MADR, always selected |
| `confirmation` | `### Confirmation` inside Decision Outcome | MADR |
| `prosAndCons` | `## Pros and Cons of the Options` | MADR, background (not approved) |
| `moreInformation` | `## More Information` | MADR, background |
| `patterns` | `## Patterns` | extension |
| `antiPatterns` | `## Anti-Patterns` | extension |
| `constraints` | `## Constraints` | extension, always selected when present |
| `agentGuidance` | `## Agent Guidance` | extension |
| `implementationReferences` | `## Implementation References` | extension |

`decision`, `consequences` and `confirmation` keep their existing
interpretation. Every other section is an optional H2 section whose content
extends to the next H1 or H2 heading; nested headings, code blocks, tables,
lists and links are preserved. Headings inside code blocks, block quotes,
lists or HTML blocks are never section boundaries. Unknown sections are
not projected, but reported as `unknown-section` info.

The **extension sections** are an optional convention of this tool, not part
of the [MADR specification](https://adr.github.io/madr/). Existing MADR
documents stay valid without them. They hold human-authored content only;
the tool never infers them from other prose:

- **Patterns**: preferred implementation approaches.
- **Anti-Patterns**: approaches to avoid.
- **Constraints**: explicitly stated architectural requirements.
- **Agent Guidance**: instructions written by humans for coding agents. It is
  content to project, never code to execute.
- **Implementation References**: links to reference implementations, relevant
  code and supporting documentation.

A realistic example ADR with all of them is in
[`docs/examples/views/docs/decisions/0001-use-postgresql.md`](docs/examples/views/docs/decisions/0001-use-postgresql.md).

### Mandatory architectural context

Reducing context must not silently remove architectural requirements.
Therefore every named view:

- always keeps the title, source and status information (status semantics and
  the non-accepted notes are the same as in the legacy view);
- always selects `decision`, `consequences` and `constraints`, in this order;
- then appends its configured sections in their configured order, without
  duplicates (listing a mandatory section again changes nothing);
- does not require any section to exist; empty or absent sections are omitted
  from Markdown.

An explicitly empty `includeSections: []` therefore delivers exactly the
mandatory context. The tool cannot know whether other prose, for example in
Context or More Information, contains further constraints. State binding
requirements in Decision Outcome, Consequences or `## Constraints`.

### Configuration

```yaml
defaultView: legacy          # optional; default legacy

views:
  planning:
    description: Architecture context for planning agents
    includeSections: [context, decisionDrivers, consideredOptions, confirmation]
  implementation:
    description: Instructions for implementation agents
    includeSections: [patterns, antiPatterns, agentGuidance, implementationReferences]
  review:
    description: Architecture compliance review
    includeSections: [antiPatterns, confirmation, implementationReferences]
  verification:
    description: Architecture verification and testing
    includeSections: [confirmation, implementationReferences]
  architecture:
    description: Comprehensive architecture context
    includeSections:
      - context
      - decisionDrivers
      - consideredOptions
      - confirmation
      - patterns
      - antiPatterns
      - agentGuidance
      - implementationReferences
      - prosAndCons
      - moreInformation

customTargets:
  - id: review-context
    path: docs/agent-context/review.md

targetViews:
  agents-md: legacy
  claude-code: implementation
  review-context: review

targets: [agents-md, claude-code, review-context]
```

A complete example is in
[`docs/examples/views/.adr-instructions.yaml`](docs/examples/views/.adr-instructions.yaml).

- `legacy` is built in and reserved. It reproduces the original projection
  exactly and cannot be redefined.
- View identifiers start with a lower-case letter and consist of lower-case
  letters, digits and hyphens. `description` is optional text, possibly
  multi-line, that states the purpose of the view. It is shown by `views list` and
  in shell completion. It is never written into instructions, so changing it
  causes no drift.
- `includeSections` is required and may be empty. Unknown or duplicated
  section identifiers are rejected.
- `defaultView` and the values of `targetViews` must name `legacy` or a
  defined view; the keys of `targetViews` must name built-in or custom
  targets (lower case). Bindings for targets that are not selected are
  allowed, and so are unused view definitions.
- There is no inheritance, expression language or template language.

### Complete projections

A view that lists every section delivers all supported ADR information. Both
[example configurations](docs/examples) define one named `full`; the name is
ordinary and not reserved:

```yaml
views:
  full:
    description: All supported ADR information
    includeSections: [confirmation, context, decisionDrivers, consideredOptions, prosAndCons, moreInformation, patterns, antiPatterns, agentGuidance, implementationReferences]
```

```sh
adr-instructions extract decision.md --view full --format yaml
adr-instructions extract decision.yaml --view full --format yaml
```

Complete refers to the metadata and sections documented here. Comments, unknown
fields and sections, ignored metadata and the original formatting are not part
of it.

### Selecting a view

The view is resolved in this order:

1. `--view <id>`. It applies to every selected target of the invocation.
2. The target's entry in `targetViews` (only `generate` and `check` with
   instruction files).
3. `defaultView`.
4. The built-in `legacy` view.

`extract`, `validate` and `generate --output -` have no target, so they use
`--view`, then `defaultView`, then `legacy`; `generate --output -` ignores
target bindings. `validate --view` validates that projection without reading
or writing instruction files.

```sh
# Progressive disclosure: start compact, ask for more rationale when needed
adr-instructions extract docs/decisions/0042.md --view implementation
adr-instructions extract docs/decisions/0042.md --view architecture

# Whole collection on stdout
adr-instructions generate --output - --view planning
adr-instructions generate --output - --view review --format json | jq '.decisions[]'

# Historical version of an ADR
git show HEAD:docs/decisions/0001.md \
  | adr-instructions extract - --view review --source-name docs/decisions/0001.md

# One target with its bound view; check compares with that view
adr-instructions generate --target review-context
adr-instructions check --target review-context
```

Include and exclude patterns and status filtering work as before and are
independent of the view. There is no automatic task classification or
relevance ranking: the caller chooses the view.

### Discovering views

View names differ between repositories. `views list` tells an agent or a script
which views exist, what they are for and what they select:

```sh
adr-instructions views list                 # for people
adr-instructions views list --format json   # for agents and scripts
adr-instructions views list --format yaml   # same data as JSON
```

```text
legacy (default)
  description: Decision Outcome, Consequences and Confirmation (built-in default)
  sections: decision, consequences, confirmation
implementation
  description: Instructions for implementation agents
  sections: decision, consequences, constraints, patterns, antiPatterns, agentGuidance, implementationReferences
```

```json
{
  "defaultView": "legacy",
  "views": [
    {
      "id": "legacy",
      "description": "Decision Outcome, Consequences and Confirmation (built-in default)",
      "sections": ["decision", "consequences", "confirmation"]
    },
    {
      "id": "implementation",
      "description": "Instructions for implementation agents",
      "sections": ["decision", "consequences", "constraints", "patterns", "antiPatterns", "agentGuidance", "implementationReferences"]
    }
  ]
}
```

(The actual output puts each section on its own line.)

- `defaultView` is the view used without `--view` and without a target binding.
- `views` holds every available view once: `legacy` first, then the configured
  views sorted by `id`.
- `description` is the configured text as decoded by YAML, or `""` if there is
  none. The text format folds it to one line and escapes control characters.
- `sections` is the effective selection in projection order, including the
  mandatory sections. It describes the view, not what the ADRs contain.
- All fields are always present. Fields may be added later.
- Target bindings are not listed. With `compatibility: maven`, named views are
  listed, but the other commands reject them; `extract`, `generate` and `check`
  accept them with `--compat default`.
- Only the configuration is read. An invalid one is an error (exit code 1).

The tool never chooses a view. An Agent Skill can leave the choice to the agent:

```markdown
Before changing code, load the architecture context:

1. Run `adr-instructions views list --format json`.
2. Choose the view whose `description` and `sections` fit the task best. If none
   fits, use `defaultView`.
3. Run `adr-instructions generate --output - --view <id>` for all decisions, or
   `adr-instructions extract <adr-file> --view <id>` for a single one.
```

If the agent chooses `implementation`, which is only an example and not a
built-in view, step 3 becomes:

```sh
adr-instructions generate --output - --view implementation
adr-instructions extract docs/decisions/0001.md --view implementation
```

Examples for coding agents:

- **Claude Code**: bind `claude-code: implementation` so `CLAUDE.md` stays
  short (its 200-line warning applies to the content of the bound view), and
  let the agent run `adr-instructions extract <adr> --view architecture` when
  it needs the rationale.
- **AGENTS.md / GitHub Copilot / Gemini CLI / Cursor**: keep `legacy` or bind
  any view per target.
- **Review agents**: generate a custom target such as
  `docs/agent-context/review.md` with the `review` view, or pipe
  `generate --output - --view review --format json` into the review tool.

### Generated Markdown of a named view

```markdown
## Architecture Decisions

(default header)

View: `review`

Decision, Consequences and Constraints state what was decided and must be
followed. Sections marked as background explain a decision; considered options
and their pros and cons are evaluated alternatives, not approved decisions.

### Use PostgreSQL

Source: `docs/decisions/0001-use-postgresql.md`

#### Decision
...
#### Consequences
...
#### Constraints
...
#### Anti-Patterns
...
#### Confirmation
...
```

Sections appear in the resolved order under canonical headings: `Decision`,
`Consequences`, `Constraints`, `Confirmation`, `Patterns`, `Anti-Patterns`,
`Agent Guidance`, `Implementation References`, and for explanatory sections
`Context and Problem Statement (background)`, `Decision Drivers (background)`,
`More Information (background)`, `Considered Options (background, not
approved)` and `Pros and Cons of the Options (background, not approved)`.
Nested headings in the source are copied as written, never shifted; MADR's
`### <option>` headings under Pros and Cons are therefore reported as
`heading-level-conflict`. The JSON output keeps each section as a separate
value, which describes the nesting more precisely.

### JSON of a named view

`--format yaml` prints the same data as YAML. The fields of the legacy JSON stay, and `view`, `selectedSections` and
`sections` are added:

```json
{
  "title": "Use PostgreSQL",
  "status": "accepted",
  "source": "docs/decisions/0001.md",
  "date": "2026-01-01",
  "decisionMakers": ["Architecture Team"],
  "view": "review",
  "selectedSections": ["decision", "consequences", "constraints", "antiPatterns", "confirmation", "implementationReferences"],
  "decision": "Chosen option: PostgreSQL.",
  "consequences": "- Database migrations must be version controlled.",
  "confirmation": "Database integration tests verify persistence behavior.",
  "sections": {
    "constraints": "- Production schema changes must use migrations.",
    "antiPatterns": "- Manual production schema changes.",
    "implementationReferences": ""
  }
}
```

- `selectedSections` is the effective selection, including selected sections
  that are absent in the source.
- `decision`, `consequences` and `confirmation` keep their meaning. When the
  view does not select `confirmation`, its value is `""`, not the source
  content.
- `sections` holds the selected additional sections in selection order; an
  absent one is `""`. The three legacy sections are not repeated there.
- Unselected content never appears. The collection envelope
  (`{"decisions": [...]}`), `null` for an excluded ADR, encoding, indentation
  and trailing newline are unchanged.

### Limits and governance

- A view is neither a permission system nor a confidentiality boundary. Every
  section remains readable in the ADR files, and generated instructions are
  context, not enforcement.
- Non-accepted ADRs are shown with their status in every view, exactly as in
  the legacy view; a view cannot present them as accepted.
- Views never change ADR status, approve decisions or rewrite ADRs, and the
  tool does not reconcile decisions with the implementation. Generating
  instructions does not mean that compliance has been verified.
- Source references are the ADR paths (or `--source-name`); no Git revisions,
  line references or implementation references are invented.
- `--compat maven` supports only the legacy view (see
  [Compatibility with the Maven plugin](#compatibility-with-the-maven-plugin)).

### Background

The idea of extending ADRs with patterns, anti-patterns and agent-specific
guidance, and of using architecture decisions throughout an AI-assisted
software development lifecycle, was inspired by the QCon San Francisco 2026
presentation "How Netflix Retrofitted Its SDLC for AI Coding Agents". Views,
section identifiers, the mandatory-section rule, target bindings, the
extension sections and the JSON format are this project's own design for a
deterministic, offline CLI. They are not features reported by Netflix, and
none of Netflix's infrastructure is reproduced. The section structure builds
on [MADR](https://adr.github.io/madr/).

### Migration

No changes are needed. Existing configuration files, ADRs, CLI invocations,
generated files and `--compat maven` output stay valid and unchanged. To adopt
views, add `## Patterns`, `## Constraints` and the other extension sections to
ADRs where useful, define `views`, and either pass `--view` or bind views to
targets.

## Targets

| Target | Default file | Line warning |
|---|---|---|
| `github-copilot` (default) | `.github/copilot-instructions.md` | above 1000 lines |
| `claude-code` | `CLAUDE.md` | above 200 lines |
| `agents-md` | `AGENTS.md` | none |
| `gemini-cli` | `GEMINI.md` | none |
| `cursor` | `.cursor/rules/adr-instructions.mdc` | none |

- A file the tool creates (or wholly replaces) for `cursor` starts with the
  frontmatter of an always-applied Cursor project rule:

  ```yaml
  ---
  description: Architecture decisions derived from the repository's ADRs
  alwaysApply: true
  ---
  ```

  An existing file's frontmatter is never changed; only its managed section is.
- Additional targets can be defined with `customTargets` in the configuration
  file and are then selected like built-in ones:

  ```yaml
  customTargets:
    - id: my-agent          # lower-case letters, digits and hyphens
      path: docs/agent/RULES.md
      lineLimit: 300        # optional; 0 = no warning
  targets: [agents-md, my-agent]
  ```

  Two targets that resolve to the same file are rejected.

- `--target` is repeatable. Duplicates are removed and order is kept. Discovery
  and parsing run once per invocation; validation and rendering run once per
  distinct view.
- Each target can receive its own view (`targetViews`, see [Views](#views)).
- `--output <path>` overrides the file of a single target. It is rejected with
  several targets.
- Line counts are the lines of generated content the tool owns: the managed
  block including its markers, or the whole file in `replace-file` mode.
  Manually maintained content is not counted. Exceeding a threshold only warns;
  nothing is truncated.

## Managed sections

In the default `managed-section` write mode, the tool owns only this block:

```markdown
<!-- adr-instructions:start -->
<!-- Generated by adr-instructions. Do not edit manually. -->

## Architecture Decisions
...
<!-- adr-instructions:end -->
```

| Existing file | Behaviour |
|---|---|
| does not exist, or is empty | created (parent directories too) |
| one valid managed section | the marker lines and the lines between them are replaced; every byte outside is preserved |
| no markers, but generated by this tool or the Maven plugin as a whole file (the generated marker is its first line) | migrated: replaced by a managed section |
| no markers, manually maintained | **refused**, unless `--initialize-managed-section` (append a section after the content) or `--overwrite-existing-file` (replace the file) |
| unmatched, reversed, duplicated markers, or a marker sharing a line with other text | refused as malformed (also with the options above) |
| not valid UTF-8 | **refused**, unless `--overwrite-existing-file` |

- Markers are recognised on lines of their own, with surrounding spaces or tabs
  allowed, also after a byte order mark at the start of the file.
- A generated marker proves that the tool owns a file only when it is the first
  line (after an optional byte order mark and the frontmatter of the target)
  and the file has no start or end marker. A file that quotes the marker, or
  whose start and end markers were deleted below your own text, is treated as
  manually maintained.
- Text added below the content of a file that was generated as a whole cannot
  be told apart from generated content and is replaced. Put your own text
  outside a managed section instead.
- Generated lines use the file's newline convention: CRLF if the file contains
  any CRLF, otherwise LF.
- Every target is validated (read, markers checked, new content computed) before
  any file is written. A problem in one target leaves all targets unmodified.
- Files whose content would not change are not rewritten.
- Each file is replaced atomically: a temporary file in the same directory is
  renamed over the target. Existing permissions are preserved where the
  platform supports it. The file is re-read just before writing, and a
  concurrent modification aborts the write.
- There is no multi-file transaction. If an unexpected I/O error occurs after
  some files were written, the error names the files already written.

`--write-mode replace-file` lets the tool own the whole file (generated marker
and body, no start/end markers). An existing, non-empty file is
protected unless it was generated as a whole, contains nothing but a managed
section, or `--overwrite-existing-file` is given.

## Standard streams

- `-` means standard input only where documented: the file argument of
  `extract` and `validate`, and `--source -` of `generate` and `validate`.
  `--output -` means standard output. Standard input is never read implicitly.
  `extract` with no argument is a usage error and does not block.
- One stdin stream is one ADR document, read until EOF. Concatenated
  documents are not split, and several YAML documents in one YADR stream are
  rejected. No temporary files are created.
- `--source-name` sets the source identifier for stdin (default `stdin`). It
  is metadata only and never used to access the filesystem. It must be
  non-empty, without surrounding whitespace or control characters, and is
  rejected when the input is not stdin.
- stdout carries only command results. Diagnostics, warnings, status lines and
  errors go to stderr. No ANSI escape sequences, banners or progress output are
  written.
- Results are computed completely (parse, validate, render) before the first
  byte is written, so invalid input never produces partial output.
- The whole input is buffered in memory, because the Markdown parser needs the
  complete document. Documents larger than 16 MiB are rejected, never
  truncated.
- Write errors on stdout are reported and give exit code 1. On Unix, writing to
  a closed pipe usually ends the process with `SIGPIPE` (shell status 141), the
  conventional behaviour of command-line tools. On Windows, the write error is
  reported and the exit code is 1.

Shell redirection such as `> architecture.md` creates or truncates the
destination **before** the tool runs. Do not redirect output onto one of the
ADRs being read.

## Architecture Context Skill

[`skills/architecture-context/SKILL.md`](skills/architecture-context/SKILL.md)
is an [Agent Skill](https://agentskills.io/) that teaches a coding agent to
retrieve the architecture context of its current task with this CLI, instead of
loading every decision up front. The responsibilities are separate:

- **ADRs** provide the authoritative architectural decisions.
- The **skill** defines the workflow for discovery, selection and retrieval.
- **`adr-instructions`** performs deterministic projections of the ADRs it is
  given. It does not search, rank or fetch them.
- The **agent** determines which ADRs and which view are relevant, and applies
  the retrieved context.

### Installing the skill

The skill needs `adr-instructions` on the `PATH` (see
[Installation](#installation)). Claude Code reads
[skills](https://code.claude.com/docs/en/skills) from `~/.claude/skills` (user
level, all projects) and from `.claude/skills` in a repository (project level,
can be committed for the team). Run from a clone of this repository:

```sh
# Bash, user level
mkdir -p ~/.claude/skills
cp -R skills/architecture-context ~/.claude/skills/

# Bash, project level
mkdir -p /path/to/project/.claude/skills
cp -R skills/architecture-context /path/to/project/.claude/skills/
```

```powershell
# PowerShell, user level
New-Item -ItemType Directory -Force "$HOME\.claude\skills" | Out-Null
Copy-Item -Recurse -Force skills\architecture-context "$HOME\.claude\skills"

# PowerShell, project level
New-Item -ItemType Directory -Force C:\path\to\project\.claude\skills | Out-Null
Copy-Item -Recurse -Force skills\architecture-context C:\path\to\project\.claude\skills
```

Claude Code can then load the skill when a task matches its description, or
directly with `/architecture-context`.

The skill is a single `SKILL.md` in the open Agent Skills format and uses no
Claude-specific features. For another agent that supports the format, copy the
directory to the location that agent documents. Only the format is portable;
no other agent has been tested.

### Configuring views for the skill

The skill works without configuration, but then only the built-in `legacy` view
exists. It omits constraints, patterns and the rationale, so the agent has to
read those sections in the original ADRs. Define at least one view for code
changes and one for everything else in the `.adr-instructions.yaml` of the
project:

```yaml
views:
  implementation:
    description: Instructions for code changes
    includeSections: [patterns, antiPatterns, agentGuidance, implementationReferences]
  full:
    description: All supported ADR information
    includeSections: [confirmation, context, decisionDrivers, consideredOptions, prosAndCons, moreInformation, patterns, antiPatterns, agentGuidance, implementationReferences]
```

The names are examples. The agent chooses by `description` and `sections`, so
describe the purpose of each view. Every configured view also contains the
decision, consequences and constraints. More views are in
[`docs/examples/views/.adr-instructions.yaml`](docs/examples/views/.adr-instructions.yaml);
see [Views](#views) for all options.

### Retrieving task-specific context

1. **Sources**: the agent finds ADR locations in `AGENTS.md`, `CLAUDE.md`,
   documentation, configuration and references in ADRs.
2. **ADRs**: it selects the relevant decisions from indexes, file names, titles
   and the search tools it already has.
3. **View**: it lists the configured [views](#views) and chooses the narrowest
   sufficient one. View names differ between repositories; only `legacy` always
   exists.
4. **Projection**: it extracts the selected ADRs and reads stdout directly in
   its context. Further ADRs or a broader view follow only when needed.

This progressive disclosure keeps unrelated decisions and sections out of the
context window. The commands are the same in Bash and PowerShell; `<id>` is an
`id` from the first one:

```sh
adr-instructions views list --format json
adr-instructions extract docs/decisions/0001.md --view <id>
adr-instructions extract docs/decisions/0002.yaml --view <id> --format json
```

[MADR and YADR](#input-formats) input and Markdown, JSON and YAML output are
supported in any combination. ADRs can also come from known external sources
that the agent is authorized to access. For a local checkout, pass its `--root`;
the file argument stays relative to the current directory:

```sh
adr-instructions extract ../architecture/docs/decisions/0007.md \
  --root ../architecture --view <id>
```

For other sources, the agent retrieves the original document with its own tools
and pipes it in, one ADR per call. The CLI itself stays offline:

```sh
git -C ../architecture show origin/main:docs/decisions/0007.md \
  | adr-instructions extract - --input-format madr \
      --source-name architecture/docs/decisions/0007.md
```

In Windows PowerShell 5.1, pipes between programs re-encode text and can corrupt
non-ASCII characters. Use a file argument or Bash there.

### Skill or instruction files

| | Skill | `generate` |
|---|---|---|
| Content | ADRs and view chosen for the task | all selected ADRs of the collection, one view per target |
| Delivery | stdout, for the current session | [instruction files](#targets) in the repository |
| Chosen by | the agent, on demand | the configuration, in advance |
| Drift check | not needed, the ADRs are read each time | `check` |

The two workflows complement each other: instruction files provide an always
present baseline without any action by the agent, and the skill adds details for
the task at hand. The skill is read-only and does not create or update
`AGENTS.md`, `CLAUDE.md` or other files unless explicitly asked to.

## Configuration

Repository-level commands read an optional `.adr-instructions.yaml` from the
repository root (`--root`, default: the current directory). Use `--config` to
choose another file. An explicitly named file must exist, and an empty value is
rejected.

```yaml
source: docs/decisions

# madr, yadr or both (see Input formats)
inputFormats: [madr]

targets:
  - agents-md
  - claude-code

acceptedStatuses:
  - accepted

include:
  - "**/*.md"

# Default: index, README and template files (see below); [] excludes nothing
exclude:
  - "**/template.md"

missingStatus: include
includeNonAccepted: false
failOnWarnings: false
allowEmpty: false
initializeManagedSection: false
overwriteExistingFile: false
writeMode: managed-section
compatibility: default
showMetadata: false

# Additional instruction files (see Targets)
customTargets: []

# Accepted section names; each list replaces the English default
sections:
  decisionOutcome: ["Decision Outcome", "Entscheidung"]
  consequences: ["Consequences", "Konsequenzen"]
  confirmation: ["Confirmation", "Bestätigung"]
  # Expected start of Decision Outcome; [] disables missing-chosen-option
  chosenOption: ["Chosen option", "Gewählte Option"]
  # MADR 2.x parts of Consequences; [] disables them
  consequenceParts: ["Positive Consequences", "Negative Consequences"]
  # Unknown ### subsections of Decision Outcome: ignore (reported) or include
  decisionOutcomeSubsections: ignore
  # Names of the sections that views can select (see Views), for example
  constraints: ["Constraints", "Randbedingungen"]

# Views (see Views); all optional
defaultView: legacy
views: {}
targetViews: {}
```

| Key | Flag | Default |
|---|---|---|
| `source` | `--source` | `docs/decisions` |
| `inputFormats` | `--input-format` (repeatable) | `[madr]` |
| `targets` | `--target` (repeatable) | `[github-copilot]` |
| `acceptedStatuses` | `--accepted-status` (repeatable) | `[accepted]` |
| `include` | `--include` (repeatable) | `["**/*.md"]`; `["**/*.yaml", "**/*.yml"]` for YADR; all three for both |
| `exclude` | `--exclude` (repeatable) | `["**/index.md", "**/README.md", "**/readme.md", "**/template.md", "**/*-template.md"]` |
| `missingStatus` | `--missing-status` (`include` or `exclude`) | `include` |
| `includeNonAccepted` | `--include-non-accepted` | `false` |
| `failOnWarnings` | `--fail-on-warnings` | `false` |
| `allowEmpty` | `--allow-empty` | `false` |
| `initializeManagedSection` | `--initialize-managed-section` | `false` |
| `overwriteExistingFile` | `--overwrite-existing-file` | `false` |
| `writeMode` | `--write-mode` | `managed-section` |
| `compatibility` | `--compat` (`default` or `maven`) | `default` |
| `showMetadata` | `--show-metadata` | `false` |
| `customTargets` | — | `[]` |
| `sections.decisionOutcome` | — | `["Decision Outcome"]` |
| `sections.consequences` | — | `["Consequences"]` |
| `sections.confirmation` | — | `["Confirmation"]` |
| `sections.chosenOption` | — | `["Chosen option", "Chosen alternative", "Selected option"]` |
| `sections.context`, `.decisionDrivers`, `.consideredOptions`, `.prosAndCons`, `.moreInformation`, `.patterns`, `.antiPatterns`, `.constraints`, `.agentGuidance`, `.implementationReferences` | — | the default heading of the section (see [Views](#views)) |
| `defaultView` | — | `legacy` |
| `views` | — | none |
| `targetViews` | — | none |
| — | `--view` | see [Selecting a view](#selecting-a-view) |

Section names must not be empty, and one name cannot be used for two sections.
Section names identify sections in documents; views select them by
identifier. If a configured name of Decision Outcome, Consequences or
Confirmation equals the *default* name of an additional section, the legacy
section takes precedence, so existing configurations stay valid.
`sections.chosenOption` may be an empty list, which disables the
`missing-chosen-option` check, but its entries must not be empty.
Error messages name the first configured name.

- Precedence: explicitly supplied flags, then the configuration file, then the
  defaults. A flag only overrides when it is given, so `--fail-on-warnings=false`
  overrides `failOnWarnings: true`.
- Repeatable flags **replace** the configured list. They do not extend it.
- Unknown keys, wrong types, invalid values and multiple YAML documents are
  rejected.
- `--root` is relative to the current directory. `--config`, `--source`,
  `--output` and the configured `source` are relative to the root. All but
  `--config` must stay inside it; a configuration file may be shared and lie
  outside the root. A file argument of `extract` or `validate` is relative to the
  current directory. Its source identifier is its root-relative path when it
  lies inside the root.
- There is no environment-variable configuration and no Git-root detection.
- `extract` uses the configuration only for status, section, metadata,
  compatibility and view settings. `generate --output -` ignores configured targets and
  file-writing options.
- `check` uses the same file-writing options as `generate`
  (`initializeManagedSection`, `overwriteExistingFile`, `writeMode`,
  `compatibility`), so it reports drift exactly when `generate` would write.

Glob semantics (`include`, `exclude`): patterns are relative to the source
directory and use `/`. `*`, `?` and `[...]` match within one path segment. A
`**` segment matches zero or more segments. Matching is case-sensitive. A
pattern without `/` matches only files directly in the source directory, so use
`**/*.md` for any depth.

The default `exclude` list skips files that often live next to ADRs but are
not ADRs: index and README pages (for example of a Jekyll or MkDocs site) and
MADR templates (`template.md`, `adr-template.md`). File names that merely
contain the word, such as `0039-use-a-template-engine.md`, are not excluded.
A configured `exclude` list or `--exclude` replaces the default list; use
`exclude: []` to exclude nothing.

When YADR is enabled, the default list also contains `template`, `*-template`
and `yadr-template-*` files with the extensions `.yaml` and `.yml`, and
`.adr-instructions.yaml`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | success (including an `extract` of a status-excluded ADR) |
| 1 | operational error, invalid arguments or configuration, validation failure, malformed or uninitialised managed section in `check` |
| 2 | `check` found instruction drift (a missing or stale target) |

Invalid arguments also print a hint to run `--help`. A process killed by a
signal, for example `SIGPIPE`, reports a shell-specific status.

## CI/CD integration

```yaml
# GitHub Actions
- run: go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
- run: adr-instructions validate --fail-on-warnings --diagnostics-format github
- run: adr-instructions check --target agents-md --target claude-code --show-diff --diagnostics-format github
# Optional: MADR template and style conformance with madrlint (needs JBang)
- run: jbang madrlint@adr/madrlint docs/decisions -n 11 --output-format github-actions
```

`adr-instructions validate` checks what the projection needs (see
[Scope and madrlint](#scope-and-madrlint)). madrlint checks template
conformance such as section order, list style and file names. `-n 11` turns
off its online link check, and it exits 1 on violations.

`check` exits 2 on drift. Run `adr-instructions generate` locally and commit the
result. `--show-diff` prints a unified diff per stale target to stderr, capped
at 200 lines per target. Only the diagnostic is capped, never the instructions.
When both versions have a managed section, the diff covers only the managed
sections, so manually maintained text never appears in it.

`check --format json` writes a report to stdout, also on drift (exit 2) and on
failures of individual targets (exit 1):

```json
{
  "upToDate": false,
  "targets": [
    {
      "target": "agents-md",
      "path": "AGENTS.md",
      "state": "stale",
      "message": "generated content differs; run 'adr-instructions generate'",
      "diff": "--- AGENTS.md (committed)\n+++ AGENTS.md (expected)\n…"
    }
  ]
}
```

`state` is one of `up-to-date`, `missing`, `stale`, `malformed`,
`uninitialized` or `error`. `diff` is present only with `--show-diff`. When
validation fails before the comparison, no report is written.

## Security and filesystem behaviour

- Markdown, YAML, configuration, paths and stdin are treated as untrusted data.
  ADR content is never executed or interpreted as instructions.
- YAML is parsed into a node tree. In MADR frontmatter, aliases are not
  expanded into values. In YADR, only aliases to scalars are resolved, with
  fixed limits (see [Supported YADR format](#supported-yadr-format)). No schema
  is ever fetched.
- Discovery never follows symbolic links. Matching links and special files
  (pipes, devices) are skipped with an info diagnostic, and a symlinked source
  directory is rejected, also when one of its parents below the root is a
  symbolic link or a Windows junction. Only regular files are read, and they are checked
  before they are opened.
- Source and output paths must resolve inside the repository root. An output
  path is rejected if any existing component is a symbolic link, if it exists
  and is not a regular file, if it is an ADR source, or if it would be
  discovered as one.
- ADR content or metadata containing managed-section markers is rejected, so generated
  files cannot get ambiguous section boundaries. This applies to every section
  a view selects.
- Views select content; they are not a permission system or confidentiality
  boundary. Agent Guidance is projected as text and never executed.
- Source ADRs are never written.

## Determinism guarantees

Canonical output contains no timestamps, host or user names, absolute paths,
environment-dependent text or locale- or terminal-dependent formatting. It
always uses LF line endings and UTF-8. ADR order is by source-relative path,
never by filesystem enumeration order. Diagnostics have a stable order.
Named views render sections in the resolved selection order, and JSON
`sections` keep that order; nothing depends on map iteration order. YAML output
is derived from the JSON output with a fixed style.

## Compatibility with the Maven plugin

Verified by tests that reuse the plugin's integration-test fixtures
(`testdata/reference`, `internal/cli/reference_test.go`):

- with `--compat maven`, the managed sections are byte-identical to the
  plugin's expected output for the `github-copilot-default`, `claude-default`
  and `agents-md-default` fixtures; in the default style the rendered decision
  blocks (from the first `### ` on) are byte-identical
- custom include patterns, multiple and all targets, reproducibility,
  protection and overwriting of manual files, `check` on current and stale
  files (diff limited to the managed section), managed-section
  initialisation and malformed sections, unknown-status handling, duplicate
  diagnostics with `failOnWarnings`, invalid-ADR failure and exclude patterns
  behave as the plugin's `verify.groovy` assertions require
- Maven-generated whole-file output is recognised and migrated

Deliberate differences in the default style (`--compat maven` removes the
first two and the status-line and empty-collection differences):

| Area | Maven plugin | This CLI |
|---|---|---|
| Generated marker | `<!-- Generated by adr-instructions-maven-plugin. … -->` as the first body line | `<!-- Generated by adr-instructions. Do not edit manually. -->` in the file wrapper, not in the canonical body. Both markers are recognised, but `check` reports plugin-generated content as stale until `generate` runs once (unless `--compat maven` is used). |
| Header wording | "…instead of editing this generated section…" | "…instead of editing these generated instructions…" (the body is also used outside managed sections) |
| Frontmatter | regex for `status` | YAML parser. Malformed YAML and unclosed frontmatter are errors, not ignored. |
| Status prefix | `startsWith` (`accepted-ish` is accepted) | first-word match (`accepted-ish` is unrecognised) |
| Title | inline markup flattened to text | inline Markdown kept as written (for example backticks) |
| Decision lead | ends at the first heading of any level | ends at the next heading of level 1–3, so `####`+ headings are preserved |
| Status line | `Status: proposed` only with `includeNonAccepted` | `` Status: `proposed` ``, also for non-accepted statuses included through `acceptedStatuses` |
| Ambiguity | duplicate Decision Outcome or subsections: first wins | rejected as errors |
| Line ending of managed file | file text normalised and re-joined | bytes outside the managed section preserved exactly |
| Empty collection | header only | header plus "No architecture decisions are currently included." |
| Default excludes | none | index, README and template files (see [Configuration](#configuration)) |
| No ADRs | `failOnNoAdrs=false` skips generation | error, or instructions saying that no decisions are included with `--allow-empty` |
| Extra | — | JSON output, stdin/stdout modes, `extract`, `validate`, marker-injection and symlink checks, more targets, metadata, configurable section names, MADR 2.x consequence parts and optional unknown Decision Outcome subsections, `misplaced-subsection`, `unknown-subsection`, `unknown-section` and `missing-chosen-option` diagnostics |

The plugin does not know MADR 2.x consequence parts. With `--compat maven`
they are not recognised unless `sections.consequenceParts` is configured
explicitly, so the projection stays the plugin's.

The plugin reads only MADR. `--compat maven` together with YADR input (an
enabled `yadr` format for a directory, or a YADR file or stream) is a usage
error, and no compatibility is claimed for YADR.

Named views are not part of the Maven plugin's format. `--compat maven` (or
`compatibility: maven`) works only with the legacy view: if the effective view
of any selected target, or of `extract`, `validate` or `generate --output -`,
is a named view, the command fails with a usage error instead of silently
falling back to legacy. Unused view definitions are allowed.

Byte-for-byte compatibility of whole files is claimed only for the managed
section with `--compat maven`. Bytes outside the managed section are preserved
by both tools as far as the plugin preserves them.

## Known limitations

- Section names are English unless configured with `sections`.
- Relative links in selected content are not rewritten (only reported).
- Heading levels inside selected content are not adjusted (only reported).
  MADR's `### <option>` headings under Pros and Cons therefore appear at the
  level of the ADR titles in views that select `prosAndCons` (reported as
  `heading-level-conflict` info).
- With `sections.decisionOutcomeSubsections: include`, a `####` heading
  inside an included subsection ends up above the generated `#####`
  subsection heading in the hierarchy (reported as `heading-level-conflict`).
- Reference links are not resolved (only reported); links written as HTML are
  copied without any report.
- Text added below a file that was generated as a whole is replaced (see
  [Managed sections](#managed-sections)).
- Deeply nested block quotes are slow to parse: 100 KB of `>` characters take
  seconds.
- Views cannot detect constraints written in arbitrary prose; only the
  sections listed in [Views](#views) are recognised.
- `misplaced-subsection` messages describe the legacy projection.
- YADR support covers the MADR port only, not the upstream Y-Statement and
  Nygard templates. References between texts are not resolved, such as a
  Markdown link definition in another field.
- In YADR, the line of a diagnostic is exact for literal blocks (`|`); for other
  styles it is the first line of the value.
- Inputs are buffered completely (16 MiB limit per document).
- Symbolic links are never followed during discovery, even inside the
  repository.
- Platform coverage: developed and tested on Windows. Linux and macOS are
  covered by the CI matrix, and the race detector runs on Linux in CI.

## Development

To find robustness problems, run `scripts/corpus.sh` against local clones of
repositories with many ADRs and compare the statistics between versions.
`testdata/corpus` holds small, self-written collections that reproduce what
such runs revealed and guards them with golden tests.

```sh
go build ./...
go build -o adr-instructions ./cmd/adr-instructions
go test ./...
go test -race ./...                 # needs cgo (a C compiler) on Windows
go test -cover ./...
go test ./internal/instructions -update   # regenerate golden files
go test ./internal/cli -run Corpus -update # regenerate corpus golden files
go test ./internal/madr -fuzz 'FuzzParse$' -fuzztime 30s
go test ./internal/madr -fuzz FuzzParseYADR -fuzztime 30s
go test ./internal/instructions -fuzz FuzzApply -fuzztime 30s
go test ./internal/instructions -fuzz FuzzViewProjection -fuzztime 30s
go test ./internal/instructions -fuzz FuzzYAMLString -fuzztime 30s
go test ./internal/instructions -fuzz FuzzMADRIsolation -fuzztime 30s   # also FuzzYADRIsolation, FuzzNewlines
bash scripts/e2e.sh ./adr-instructions    # end-to-end shell pipelines (needs jq)
bash scripts/corpus.sh ./adr-instructions /path/to/clone[@docs/decisions]  # diagnostics statistics of real repositories
goreleaser check                          # validate .goreleaser.yaml
```

Layout:

```text
cmd/adr-instructions   entry point (exit code mapping only)
internal/madr          MADR and YADR parsing, canonical section model, status, validation (no I/O)
internal/instructions  views and projection, Markdown/JSON/YAML rendering, targets, managed sections, diff (no I/O)
internal/repository    discovery, globbing, safe reads, atomic writes, path checks
internal/config        configuration file, defaults, validation
internal/cli           Cobra commands, flag resolution, streams, exit codes
testdata               fixtures, including adapted reference fixtures
testdata/corpus        self-written ADR collections modelled on real repositories, with golden output
testdata/yadr          upstream YADR documents (unmodified) and equivalent MADR/YADR fixtures
docs/examples/views    example ADR and configuration with views
docs/examples/yadr     example YADR and configuration
skills                 Agent Skill for on-demand architecture context
```

Design notes on the two input formats: `internal/madr` holds the canonical
model and one parser per format, because MADR and YADR share the same
information model; only the concrete syntax differs. Sections are Markdown text
in the JSON contract, so the YADR parser composes lists and headings once, and
views and renderers need no knowledge of the input format. YAML output is
converted from the JSON bytes so that the two cannot diverge.

Release versions are injected with
`-ldflags "-X github.com/ungerts/adr-instructions/internal/cli.version=<version>"`.
Binaries installed with `go install …@<version>` report the module version.
Local builds report `dev`.

## License

Apache License 2.0, see [LICENSE](LICENSE). The fixtures in `testdata/reference`
are copied from adr-instructions-maven-plugin (Apache-2.0). See
[testdata/reference/NOTICE.md](testdata/reference/NOTICE.md). The files in
`testdata/yadr/upstream` are copied from adr/yadr (MIT OR CC0-1.0). See
[testdata/yadr/upstream/NOTICE.md](testdata/yadr/upstream/NOTICE.md).
