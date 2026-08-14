// Command ocp gerencia múltiplos perfis de configuração do OpenCode.
package main

import (
	"os"

	"github.com/nboliv/ocp/internal/cli"
)

// version é preenchida em tempo de build (-X main.version=...).
var version = "dev"

func main() {
	os.Exit(cli.Run(version, os.Stderr))
}
