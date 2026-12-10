# Reference fixtures

The directories in this folder are copied, unmodified, from the integration
tests (`src/it/<name>/`) of the adr-instructions-maven-plugin:

- Project: https://github.com/ungerts/adr-instructions-maven-plugin
- Commit: `c518825b11f53f68d287f4163898487bcf91735b`
- License: Apache License, Version 2.0 (see the `LICENSE` file at the root of
  this repository, which is the same license)

Only the ADR documents, existing instruction files and `expected-managed.md`
files were copied. Maven-specific files (`pom.xml`, `invoker.properties`,
`verify.groovy`) were not. The assertions of the original `verify.groovy`
scripts are reimplemented in `internal/cli/reference_test.go`.

The ADR documents are test data. Their content describes fictional
architecture decisions and is not guidance for this repository.
