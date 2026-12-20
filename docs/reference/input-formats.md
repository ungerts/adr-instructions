# Input formats

How ADRs are selected, parsed and classified by status:

- [Supported MADR format](#supported-madr-format)
- [Supported YADR format](#supported-yadr-format)
- [Status handling](#status-handling)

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
  follow the enabled formats (see [Configuration](configuration.md)). Configured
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

### Extracted information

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
below. [Views](../guides/views.md) can select the standard sections and optional
extension sections (`## Patterns`, `## Anti-Patterns`, `## Constraints`,
`## Agent Guidance`, `## Implementation References`); unknown sections are
never projected, but reported (`unknown-section`).

### MADR parsing rules

- Headings are found with a CommonMark parser (Goldmark). Only top-level
  headings are section boundaries. Headings inside fenced or indented code
  blocks, block quotes, lists and HTML blocks or comments are content. ATX and
  setext headings are both supported.
- Section names match case-insensitively after trimming and collapsing
  whitespace. Inline markup is ignored for matching, so `### *Consequences*`
  matches. Alternative names (for example in another language) can be
  configured with `sections` (see [Configuration](configuration.md)); the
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
| `x-adr-instructions.patterns`, `.anti-patterns`, `.constraints`, `.agent-guidance`, `.implementation-references` | the [extension sections](../guides/views.md#section-identifiers) | a text as written, or a list as bullet list |

### YADR mapping rules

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

### YADR validation rules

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
supported. A complete example is in [`docs/examples/yadr`](../examples/yadr).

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
