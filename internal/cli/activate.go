package cli

import (
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
)

func newActivateCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:                "activate [--] <command> [args...]",
		Short:              "Run a command with the effective profile",
		Args:               cobra.MinimumNArgs(1),
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("give the command to run")
			}
			if args[0] == "--" {
				args = args[1:]
			}
			if len(args) == 0 {
				return fmt.Errorf("give the command to run")
			}

			sel, err := env.Store.Select(env.Cwd())
			if err != nil {
				return err
			}
			if sel.Name == "" || !env.Store.Exists(sel.Name) {
				return fmt.Errorf("no active profile; bind one with: ocp bind <profile>")
			}
			dir, err := env.Store.Resolve(sel.Name)
			if err != nil {
				return err
			}
			bin, err := exec.LookPath(args[0])
			if err != nil {
				return fmt.Errorf("command %q not found on PATH: %w", args[0], err)
			}
			envVars, err := launch.Environ(env.Store, sel.Name, dir, env.RealHome(), launch.OptionsFromEnv())
			if err != nil {
				return err
			}
			return env.Launcher.Launch(bin, args[1:], envVars)
		},
	}
}
