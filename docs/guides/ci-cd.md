# CI/CD integration

## GitHub Actions

```yaml
# GitHub Actions
- run: go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
- run: adr-instructions validate --fail-on-warnings --diagnostics-format github
- run: adr-instructions check --target agents-md --target claude-code --show-diff --diagnostics-format github
# Optional: MADR template and style conformance with madrlint (needs JBang)
- run: jbang madrlint@adr/madrlint docs/decisions -n 11 --output-format github-actions
```

`adr-instructions validate` checks what the projection needs (see
[Scope and madrlint](../reference/diagnostics.md#scope-and-madrlint)). madrlint checks template
conformance such as section order, list style and file names. `-n 11` turns
off its online link check, and it exits 1 on violations.

## Drift detection

`check` exits 2 on drift. Run `adr-instructions generate` locally and commit the
result. `--show-diff` prints a unified diff per stale target to stderr, capped
at 200 lines per target. Only the diagnostic is capped, never the instructions.
When both versions have a managed section, the diff covers only the managed
sections, so manually maintained text never appears in it.

## JSON report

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
