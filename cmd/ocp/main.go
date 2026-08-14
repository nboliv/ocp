// Command ocp manages multiple OpenCode configuration profiles.
package main

import (
	"os"

	"github.com/nboliv/ocp/internal/cli"
)

// version is filled in at build time (-X main.version=...).
var version = "dev"

func main() {
	os.Exit(cli.Run(version, os.Stderr))
}
