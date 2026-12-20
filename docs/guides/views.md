# Views

Different agents in a software development lifecycle need different parts of
an architecture decision. A planning agent needs the rationale and the
considered options, an implementation agent needs patterns and anti-patterns,
a review agent needs anti-patterns and verification criteria, and a testing
agent needs the confirmation criteria. A **view** is a named, declarative
projection that selects which recognised ADR sections are delivered.

- The **ADRs**, MADR or YADR, are the single source of truth. Views never add,
  change or summarise content; selected MADR sections are copied verbatim, and
  YADR values are copied as decoded by YAML.
- A **view** decides *what* is delivered.
- A **target** decides *where* it is delivered (`claude-code` is a target,
  `implementation` is a view). Views and targets are independent: any target
  can receive any view.

Views are opt-in. Without view configuration every command behaves exactly as
before, byte for byte. There is no fixed role model: define the views your
agents and workflows need.

## Section identifiers

Views select sections by stable, language-independent identifiers. The
heading names that identify a section in a document are configured separately
with `sections` (see [Configuration](../reference/configuration.md)).

The table shows the MADR headings. The corresponding YADR fields are listed in
[Supported YADR format](../reference/input-formats.md#supported-yadr-format).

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
[`docs/examples/views/docs/decisions/0001-use-postgresql.md`](../examples/views/docs/decisions/0001-use-postgresql.md).

## Mandatory architectural context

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

## Configuration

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
[`docs/examples/views/.adr-instructions.yaml`](../examples/views/.adr-instructions.yaml).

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

## Complete projections

A view that lists every section delivers all supported ADR information. Both
[example configurations](../examples) define one named `full`; the name is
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

## Selecting a view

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

## Discovering views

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

## Generated Markdown of a named view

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

## JSON of a named view

The fields of the legacy JSON stay, and `view`, `selectedSections` and
`sections` are added. `--format yaml` prints the same data as YAML.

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

## Limits and governance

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
  [Compatibility with the Maven plugin](../concepts/maven-compatibility.md#compatibility-with-the-maven-plugin)).

## Background

The idea of extending ADRs with patterns, anti-patterns and agent-specific
guidance, and of using architecture decisions throughout an AI-assisted
software development lifecycle, was inspired by the QCon San Francisco 2026
presentation "How Netflix Retrofitted Its SDLC for AI Coding Agents". Views,
section identifiers, the mandatory-section rule, target bindings, the
extension sections and the JSON format are this project's own design for a
deterministic, offline CLI. They are not features reported by Netflix, and
none of Netflix's infrastructure is reproduced. The section structure builds
on [MADR](https://adr.github.io/madr/).

## Migration

No changes are needed. Existing configuration files, ADRs, CLI invocations,
generated files and `--compat maven` output stay valid and unchanged. To adopt
views, add `## Patterns`, `## Constraints` and the other extension sections to
ADRs where useful, define `views`, and either pass `--view` or bind views to
targets.
