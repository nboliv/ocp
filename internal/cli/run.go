package cli

// Entry point.
//
// Translating an error into an exit code lives here, and not in main, because
// it is a CLI decision: an opencode that exits with 3 has to make ocp exit with
// 3, or else scripts chaining the two lose the information.

import (
	"errors"
	"fmt"
	"io"

	"github.com/nboliv/ocp/internal/launch"
)

// Run assembles the root command, runs it and returns the process exit code.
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
