package cli

// Ponto de entrada.
//
// A tradução de erro para código de saída mora aqui, e não no main, porque ela
// é uma decisão da CLI: um opencode que sai com 3 tem que fazer o ocp sair com
// 3, senão scripts que encadeiam os dois perdem a informação.

import (
	"errors"
	"fmt"
	"io"

	"github.com/nboliv/ocp/internal/launch"
)

// Run monta o comando raiz, executa e devolve o código de saída do processo.
func Run(version string, stderr io.Writer) int {
	env, err := NewEnv()
	if err != nil {
		fmt.Fprintf(stderr, "ocp: %v\n", err)
		return 1
	}

	root := NewRootCmd(env)
	root.Version = version
	if err := root.Execute(); err != nil {
		var exitErr *launch.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.Code
		}
		fmt.Fprintf(stderr, "ocp: %v\n", err)
		return 1
	}
	return 0
}
