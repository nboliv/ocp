// Package launch decides how opencode is opened: which binary to run, with
// what environment, and under which isolation.
//
// It is the most delicate part of ocp — the shadow HOME, the XDG roots and
// strict mode are all resolved here — and that is why it gets a package with a
// name of its own, instead of living in some "util" next to the command-line
// helpers.
package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/nboliv/ocp/internal/profile"
)

// EnvBin allows pointing at a different opencode binary (handy in tests).
const EnvBin = "OCP_OPENCODE_BIN"

// DefaultBin is the binary looked up on PATH when OCP_OPENCODE_BIN is unset.
const DefaultBin = "opencode"

// ExitError signals that the child process ended with a specific exit code,
// which ocp must propagate.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("opencode exited with code %d", e.Code) }

// Launcher abstracts "run opencode", so that the commands can be tested
// without the binary installed.
type Launcher interface {
	// Launch runs bin with args (without argv[0]) and the environment env.
	// On success via exec(2), the call does not return.
	Launch(bin string, args []string, env []string) error
}

// ExecLauncher replaces the current process via syscall.Exec, keeping signals,
// stdin and stdout intact. If the exec fails, it falls back to os/exec,
// propagating the exit code.
type ExecLauncher struct{}

// Launch implements Launcher.
func (ExecLauncher) Launch(bin string, args []string, env []string) error {
	argv := append([]string{bin}, args...)

	// Success here does not return: the current process becomes opencode.
	execErr := syscall.Exec(bin, argv, env)

	cmd := exec.Command(bin, args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return &ExitError{Code: ee.ExitCode()}
		}
		return fmt.Errorf("could not run %s (exec: %v): %w", bin, execErr, err)
	}
	return nil
}

// LookBin resolves the path to the opencode binary.
func LookBin() (string, error) {
	bin := DefaultBin
	if v := os.Getenv(EnvBin); v != "" {
		bin = v
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Errorf("binary %q not found on PATH: %w", bin, err)
	}
	return path, nil
}

// LookBinFor resolves a profile's opencode binary, in this order: the one the
// profile pinned (.ocp-bin), OCP_OPENCODE_BIN, and "opencode" from PATH.
//
// The per-profile binary is what lets you test an opencode build in a single
// profile, without swapping the one used by the rest of the machine.
func LookBinFor(store *profile.Store, name string) (string, error) {
	bin := store.Bin(name)
	if bin == "" {
		return LookBin()
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Errorf("binary %q, pinned by profile %q in %s, not found: %w",
			bin, name, profile.BinMarker, err)
	}
	return path, nil
}
