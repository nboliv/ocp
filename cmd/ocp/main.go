// Command ocp gerencia múltiplos perfis de configuração do OpenCode.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/nboliv/ocp/internal/cmdutil"
)

func main() {
	os.Exit(run())
}

func run() int {
	env, err := cmdutil.NewEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ocp: %v\n", err)
		return 1
	}

	if err := newRootCmd(env).Execute(); err != nil {
		var exitErr *cmdutil.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		fmt.Fprintf(os.Stderr, "ocp: %v\n", err)
		return 1
	}
	return 0
}
