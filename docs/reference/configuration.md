# Configuration

Repository-level commands read an optional `.adr-instructions.yaml` from the
repository root (`--root`, default: the current directory). Use `--config` to
choose another file. An explicitly named file must exist, and an empty value is
rejected.

## Example

The parenthesised references in the comments are explained in
[Input formats](input-formats.md), [Targets](instruction-files.md#targets) and
[Views](../guides/views.md).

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

## Keys, flags and defaults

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
| `sections.consequenceParts` | — | `["Positive Consequences", "Negative Consequences"]`; not recognised by default with `--compat maven` |
| `sections.decisionOutcomeSubsections` | — | `ignore` (or `include`) |
| `sections.context`, `.decisionDrivers`, `.consideredOptions`, `.prosAndCons`, `.moreInformation`, `.patterns`, `.antiPatterns`, `.constraints`, `.agentGuidance`, `.implementationReferences` | — | the default heading of the section (see [Views](../guides/views.md)) |
| `defaultView` | — | `legacy` |
| `views` | — | none |
| `targetViews` | — | none |
| — | `--view` | see [Selecting a view](../guides/views.md#selecting-a-view) |

## Section names

Section names must not be empty, and one name cannot be used for two sections.
Section names identify sections in documents; views select them by
identifier. If a configured name of Decision Outcome, Consequences or
Confirmation equals the *default* name of an additional section, the legacy
section takes precedence, so existing configurations stay valid.
`sections.chosenOption` may be an empty list, which disables the
`missing-chosen-option` check, but its entries must not be empty.
Error messages name the first configured name.

## Precedence and paths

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
  compatibility and view settings and, for standard input, `inputFormats`. `generate --output -` ignores configured targets and
  file-writing options.
- `check` uses the same file-writing options as `generate`
  (`initializeManagedSection`, `overwriteExistingFile`, `writeMode`,
  `compatibility`), so it reports drift exactly when `generate` would write.

## Include and exclude patterns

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
