# Output formats

The Markdown, JSON and YAML contracts of the default `legacy` view. Named views
extend them; see
[Generated Markdown of a named view](../guides/views.md#generated-markdown-of-a-named-view)
and
[JSON of a named view](../guides/views.md#json-of-a-named-view).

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
  lines follow the Source/Status lines when the frontmatter (in YADR,
  `metadata`) provides them.
- For the same view, the body is identical for every target and for
  `generate --output -`; only the file wrapper differs. Targets bound to
  different views (`targetViews`) receive different bodies.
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
- `status` is the original value from the frontmatter or YADR `metadata`. Section values are the same
  Markdown as in the Markdown output.
- The output is indented with two spaces, ends with a newline and is valid
  UTF-8. HTML characters are not escaped. It contains no diagnostics,
  timestamps or absolute paths.
- Compatibility: fields may be added in the future. Existing fields will not be
  renamed or change meaning within a major version.
- With a named view, each decision additionally carries `view`,
  `selectedSections` and `sections` (see [Views](../guides/views.md)). The legacy view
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
