// Command adr-instructions turns MADR architecture decision records into
// deterministic instructions for AI coding agents.
package main

import (
	"os"

	"github.com/ungerts/adr-instructions/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
