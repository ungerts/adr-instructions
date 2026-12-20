# CLI reference

Commands, standard-stream behaviour and exit codes. Flags that correspond to a
configuration key are listed with their defaults in
[Configuration](configuration.md#keys-flags-and-defaults).

## Commands

| Command | Reads | Writes stdout | Modifies files |
|---|---|---|---|
| `extract <file\|->` | one ADR file or stdin | projection (Markdown, JSON or YAML) | never |
| `validate [file\|-]` | ADR directory, one file, or stdin | nothing (diagnostics on stderr) | never |
| `generate` | ADR directory or stdin (`--source -`) | dry-run report only | instruction files (not with `--dry-run` or `--output -`) |
| `generate --output -` | ADR directory or stdin | canonical instructions (Markdown, JSON or YAML) | never |
| `check` | ADR directory and instruction files | JSON report with `--format json`, otherwise nothing (report on stderr) | never |
| `views list` | configuration only | available views (text, JSON or YAML) | never |

### Command semantics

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
  [Discovering views](../guides/views.md#discovering-views)). It reads no ADRs, so it works without
  an ADR directory.

### Common flags

Global flag: `--diagnostics-format text|json|github` selects the diagnostics
format on stderr (see [Validation and diagnostics](diagnostics.md)).

`extract`, `generate`, `check` and `validate` accept `--view <id>` to select
which ADR sections are delivered (see [Views](../guides/views.md)), and
`--input-format madr|yadr` to select how ADRs are parsed (see
[Input formats](input-formats.md)). `--format` selects the output format.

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

## Exit codes

| Code | Meaning |
|---|---|
| 0 | success (including an `extract` of a status-excluded ADR) |
| 1 | operational error, invalid arguments or configuration, validation failure, malformed or uninitialised managed section in `check` |
| 2 | `check` found instruction drift (a missing or stale target) |

Invalid arguments also print a hint to run `--help`. A process killed by a
signal, for example `SIGPIPE`, reports a shell-specific status.
