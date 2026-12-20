# Installation

With Go 1.26 or newer:

```sh
go install github.com/ungerts/adr-instructions/cmd/adr-instructions@latest
```

The entry point lives in `cmd/adr-instructions`, so a bare `go install .` at
the repository root does not build the CLI. From a clone, use:

```sh
go install ./cmd/adr-instructions
# or
go build -o adr-instructions ./cmd/adr-instructions
```

Release archives for Linux, macOS and Windows (amd64 and arm64) are built with
GoReleaser when a `v*` tag is pushed.
