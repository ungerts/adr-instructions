# AGENTS.md

`adr-instructions` is an offline Go CLI that projects MADR and YADR documents into
deterministic instruction files for coding agents. ADRs are the source of
truth; generated instructions are context, not proof of compliance.

The documents in `docs/guides`, `docs/reference` and `docs/concepts` are the
authoritative behavior contract; `docs/README.md` is the index. Read the document
for the area you change. `README.md` is an overview that links to them. This
repository has no ADRs of its own: those in `testdata/` and `docs/examples/` are
fixtures and examples, never policy for this codebase.

## Invariants

- Copy selected ADR content verbatim, sliced from the source by line range.
  Never re-render, summarize, translate, infer, rewrite links, or shift heading
  levels; report such problems as diagnostics instead.
- YADR values are copied as decoded by YAML; add only the structure that
  "Supported YADR format" in `docs/reference/input-formats.md` lists.
- Limit normalization to what "Supported MADR format" and "Supported YADR
  format" in `docs/reference/input-formats.md` list.
- Keep output identical for identical input: no timestamps, absolute paths,
  environment- or locale-dependent text, or map iteration order.
- Add no network access, telemetry, or language model use.
- Never write to source ADRs or execute their content.
- Keep output without view configuration (the `legacy` view) byte-identical.
- Named views always select `decision`, `consequences`, and `constraints`.

## Package boundaries

- `internal/madr` (MADR and YADR parsing, status, validation) and `internal/instructions`
  (views, rendering, managed sections, diff) perform no I/O. Keep them pure.
- Put discovery, path checks, reads, and writes in `internal/repository`;
  configuration loading and validation in `internal/config`.
- Keep flags, streams, and exit codes in `internal/cli`. Route commands through
  the shared `analyze` pipeline so that they cannot diverge.

## CLI and filesystem contracts

- Write only command results to stdout; diagnostics, status lines, and errors
  go to stderr. Finish validation and rendering before the first output byte.
- Exit codes: 0 success, 1 any error, 2 only for drift found by `check`.
- `extract`, `validate`, `check`, `generate --dry-run`, and
  `generate --output -` must not modify files.
- `check` must report drift exactly when `generate` with the same settings
  would write.
- Preserve every byte outside the managed section. Refuse malformed markers,
  and unmanaged files unless the user opts in by flag or configuration.
- Keep paths inside the root, and reject symbolic links in output paths and
  during discovery.
- Preflight all targets before writing any. Each file is replaced atomically,
  but there is no multi-file transaction; do not claim or imply one.
- JSON fields may be added, but not renamed or given a new meaning.
- `--compat maven` must match the plugin's managed sections byte for byte and
  reject named views. Keep default-style differences out of that mode.

## Changes

- Do not change a documented contract unless the task calls for it. If code,
  tests, and documentation disagree, report the conflict instead of choosing a
  side.
- When observable behavior changes, update the document in `docs/` that covers it
  (including the diagnostic, flag, and configuration tables), `README.md` if its
  overview is affected, and the Cobra help text. Keep each contract in one
  document and link to it from others.
- Do not edit `testdata/reference`: it is copied unmodified from the Maven
  plugin (see its `NOTICE.md`). The same holds for `testdata/yadr/upstream`.

## Verification

For every code change, run what CI runs on all platforms:

```sh
gofmt -l .        # must print nothing
go vet ./...
go test ./...
```

When relevant, also run:

- CLI, stream, or file-writing changes:
  `go build -o adr-instructions ./cmd/adr-instructions`, then
  `bash scripts/e2e.sh ./adr-instructions` (needs Bash and `jq`).
- Parser changes: `go test ./internal/madr -fuzz 'FuzzParse$' -fuzztime 30s`;
  for YADR, use `FuzzParseYADR`. YAML output: `FuzzYAMLString` in
  `internal/instructions`.
- Managed-section changes:
  `go test ./internal/instructions -fuzz FuzzApply -fuzztime 30s`; for views,
  use `FuzzViewProjection` instead.
- Concurrency: `go test -race ./...` (needs cgo and a C compiler).
- Intended output changes: regenerate golden files with
  `go test ./internal/instructions -update` and
  `go test ./internal/cli -run Corpus -update`, then review and explain every
  diff. Never use `-update` just to make a failing test pass.

Symlink tests skip themselves where links cannot be created, which is common on
Windows. Report skipped tests and any check you could not run.
