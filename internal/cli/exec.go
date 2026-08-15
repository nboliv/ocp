package cli

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
)

const execLong = `Run any command inside a profile's shadow HOME.

This is how you install a skill into a single profile. "npx skills" resolves the
global directory from $HOME, so running it under the sandbox writes into
<profile>/.agents/skills instead of ~/.agents/skills:

  ocp exec backend -- npx skills add mattpocock/skills -g

Careful: the shadow HOME isolates everything, not just skills. An
"ocp exec X -- claude" would run Claude Code with an empty ~/.claude.`

func newExecCmd(env *Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec <profile> [--] <command> [args...]",
		Short: "Run a command with the profile's shadow HOME",
		Long:  execLong,
		Example: `  ocp exec backend -- npx skills add mattpocock/skills -g
  ocp exec backend -- npx skills list -g
  ocp exec backend -- env`,
		// The command may have flags of its own (-g, --force) that are not
		// ours.
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExec(cmd, env, args)
		},
	}
	return cmd
}

func runExec(cmd *cobra.Command, env *Env, args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		return cmd.Help()
	}
	if len(args) == 0 {
		return fmt.Errorf("give the profile and the command — e.g.: ocp exec backend -- npx skills list -g")
	}

	name := args[0]
	rest := args[1:]
	// The "--" is optional: it is only there for the shell and for human
	// readers.
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return fmt.Errorf("give the command to run — e.g.: ocp exec %s -- npx skills list -g", name)
	}

	dir, err := env.Store.Resolve(name)
	if err != nil {
		return err
	}

	bin, err := exec.LookPath(rest[0])
	if err != nil {
		return fmt.Errorf("command %q not found on PATH: %w", rest[0], err)
	}

	// Always isolated: running exec without the sandbox would be the same as
	// running the command straight from the shell, and would write into the
	// real home. The profile's strict mode, when marked, comes along — so that
	// "ocp exec X -- opencode" sees the same as "ocp X".
	envVars, err := launch.Environ(env.Store, name, dir, env.RealHome(), launch.Options{})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "ocp: %s (HOME of profile %q)\n", strings.Join(rest, " "), name)
	return env.Launcher.Launch(bin, rest[1:], envVars)
}
