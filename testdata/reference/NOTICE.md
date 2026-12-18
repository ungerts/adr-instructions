# Reference fixtures

The directories in this folder are copied, unmodified, from the integration
tests (`src/it/<name>/`) of the adr-instructions-maven-plugin:

- Project: https://github.com/ungerts/adr-instructions-maven-plugin
- Commit: `c518825b11f53f68d287f4163898487bcf91735b`
- License: Apache License, Version 2.0 (see the `LICENSE` file at the root of
  this repository, which is the same license)

Fixtures: agents-md-default, all-targets, check-current, check-stale,
claude-default, custom-pattern, excludes, fail-on-warnings,
github-copilot-default, invalid-adr, managed-section-existing,
managed-section-initialize, managed-section-malformed, multiple-targets,
no-adrs, overwrite-existing-file, protect-existing-file, reproducible,
unknown-status.

Only the ADR documents, existing instruction files and `expected-managed.md`
files were copied. Maven-specific files (`pom.xml`, `invoker.properties`,
`verify.groovy`) were not. The assertions of the original `verify.groovy`
scripts are reimplemented in `internal/cli/reference_test.go`, adapted to the
command-line interface (log messages, and `no-adrs`, where this tool requires
`--allow-empty` instead of skipping generation). Assertions on the plugin's
generated marker run with `--compat maven`.

The ADR documents are test data. Their content describes fictional
architecture decisions and is not guidance for this repository.
