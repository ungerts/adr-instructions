# Guarantees and limitations

Generated instructions give agents architectural **context**. They are not
mechanical enforcement and not a security boundary. Keep enforcing
architectural constraints with tests, static analysis and architecture
verification tools.

Related contracts are documented with their topic: protection of manually
maintained content and atomic writes in
[Managed sections](../reference/instruction-files.md#managed-sections), stream
behaviour and input limits in
[Standard streams](../reference/cli.md#standard-streams), and the limits of
views in [Limits and governance](../guides/views.md#limits-and-governance).

## Security and filesystem behaviour

- Markdown, YAML, configuration, paths and stdin are treated as untrusted data.
  ADR content is never executed or interpreted as instructions.
- YAML is parsed into a node tree. In MADR frontmatter, aliases are not
  expanded into values. In YADR, only aliases to scalars are resolved, with
  fixed limits (see [Supported YADR format](../reference/input-formats.md#supported-yadr-format)). No schema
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

## Known limitations

- MADR section names are English unless configured with `sections`.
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
  [Managed sections](../reference/instruction-files.md#managed-sections)).
- Deeply nested block quotes are slow to parse: 100 KB of `>` characters take
  seconds.
- Views cannot detect constraints written in arbitrary prose; only the
  sections listed in [Views](../guides/views.md) are recognised.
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
