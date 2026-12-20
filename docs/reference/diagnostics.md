# Validation and diagnostics

## Diagnostics formats

Diagnostics go to stderr, one per entry. The format is chosen with the global
flag `--diagnostics-format`:

| Format | Output |
|---|---|
| `text` (default) | `<severity>: <source>[:<line>]: <message> [<code>]`, with control characters escaped (for example `\x1b`) |
| `json` | JSON Lines: `{"severity":"warning","code":"…","source":"…","line":12,"message":"…"}` (`line` is 0 when unknown) |
| `github` | GitHub Actions workflow commands, for example `::warning file=docs/decisions/0001.md,line=12,title=relative-link::…`, shown as pull-request annotations (`info` becomes `::notice`). Values are escaped as GitHub requires. |

Status lines and summaries of `generate`, `check` and `validate` stay plain
text.

## Diagnostic codes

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

## Reporting rules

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

## Scope and madrlint

Validation covers only what affects the projection: structure the tool reads,
content that changes meaning when copied, and collection-level ambiguity. It is
not a MADR template linter. For template and style conformance, run
[madrlint](https://github.com/adr/madrlint) alongside (see
[CI/CD integration](../guides/ci-cd.md)).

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
