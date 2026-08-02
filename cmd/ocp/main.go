// Command ocp gerencia múltiplos perfis de configuração do OpenCode.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/nboliv/ocp/internal/cmdutil"
)

// version é preenchida em tempo de build (-X main.version=...).
var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	env, err := cmdutil.NewEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ocp: %v\n", err)
		return 1
	}

	root := newRootCmd(env)
	root.Version = version
	if err := root.Execute(); err != nil {
		var exitErr *cmdutil.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		fmt.Fprintf(os.Stderr, "ocp: %v\n", err)
		return 1
	}
	return 0
}
