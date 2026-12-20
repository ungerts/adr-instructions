# Contributing

The documents in [docs](docs/README.md) are the authoritative description of the
behaviour. Update them together with any change to observable behaviour.
[AGENTS.md](AGENTS.md) lists the project invariants, package boundaries and the
checks to run for each kind of change.

## Build and test

To find robustness problems, run `scripts/corpus.sh` against local clones of
repositories with many ADRs and compare the statistics between versions.
`testdata/corpus` holds small, self-written collections that reproduce what
such runs revealed and guards them with golden tests.

```sh
go build ./...
go build -o adr-instructions ./cmd/adr-instructions
go test ./...
go test -race ./...                 # needs cgo (a C compiler) on Windows
go test -cover ./...
go test ./internal/instructions -update   # regenerate golden files
go test ./internal/cli -run Corpus -update # regenerate corpus golden files
go test ./internal/madr -fuzz 'FuzzParse$' -fuzztime 30s
go test ./internal/madr -fuzz FuzzParseYADR -fuzztime 30s
go test ./internal/instructions -fuzz FuzzApply -fuzztime 30s
go test ./internal/instructions -fuzz FuzzViewProjection -fuzztime 30s
go test ./internal/instructions -fuzz FuzzYAMLString -fuzztime 30s
go test ./internal/instructions -fuzz FuzzMADRIsolation -fuzztime 30s   # also FuzzYADRIsolation, FuzzNewlines
bash scripts/e2e.sh ./adr-instructions    # end-to-end shell pipelines (needs jq)
bash scripts/corpus.sh ./adr-instructions /path/to/clone[@docs/decisions]  # diagnostics statistics of real repositories
goreleaser check                          # validate .goreleaser.yaml
```

## Repository layout

```text
cmd/adr-instructions   entry point (exit code mapping only)
internal/madr          MADR and YADR parsing, canonical section model, status, validation (no I/O)
internal/instructions  views and projection, Markdown/JSON/YAML rendering, targets, managed sections, diff (no I/O)
internal/repository    discovery, globbing, safe reads, atomic writes, path checks
internal/config        configuration file, defaults, validation
internal/cli           Cobra commands, flag resolution, streams, exit codes
testdata               fixtures, including adapted reference fixtures
testdata/corpus        self-written ADR collections modelled on real repositories, with golden output
testdata/yadr          upstream YADR documents (unmodified) and equivalent MADR/YADR fixtures
docs/examples/views    example ADR and configuration with views
docs/examples/yadr     example YADR and configuration
skills                 Agent Skill for on-demand architecture context
```

## Design notes on the two input formats

`internal/madr` holds the canonical model and one parser per format, because
MADR and YADR share the same information model; only the concrete syntax differs. Sections are Markdown text
in the JSON contract, so the YADR parser composes lists and headings once, and
views and renderers need no knowledge of the input format. YAML output is
converted from the JSON bytes so that the two cannot diverge.

## Release versions

Release versions are injected with
`-ldflags "-X github.com/ungerts/adr-instructions/internal/cli.version=<version>"`.
Binaries installed with `go install …@<version>` report the module version.
Local builds report `dev`.
