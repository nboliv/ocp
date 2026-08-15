package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newMoveCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:     "mv <old> <new>",
		Aliases: []string{"move", "rename"},
		Short:   "Rename a profile",
		Long: "Renames the profile and everything indexed by its name: the main\n" +
			"agent, the \"default_agent\" in opencode.json, the isolated data and the\n" +
			"current-profile record.\n\n" +
			"The old shadow HOME is discarded — it holds only symlinks and is rebuilt\n" +
			"on the next launch.\n\n" +
			"A project binding (.ocp) pointing at the old name is not updated: it may\n" +
			"be anywhere on disk. \"ocp doctor\" cannot reach it, but ocp itself warns\n" +
			"when opening.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			src, dst := args[0], args[1]
			dir, err := env.Store.Move(src, dst)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if src == dst {
				fmt.Fprintf(out, "profile %q is already called that\n", dst)
				return nil
			}
			fmt.Fprintf(out, "profile %q renamed to %q in %s\n", src, dst, dir)
			if env.Store.DataIsolated(dst) {
				fmt.Fprintf(out, "  isolated data moved to %s\n", env.Store.DataPath(dst))
			}
			return nil
		},
	}
}
