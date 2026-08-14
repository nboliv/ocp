package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

const bindLong = `Tie the current directory to a profile.

It writes an .ocp file holding the profile name. From then on, a bare "ocp"
opens that profile whenever it is called from here or from any subdirectory —
with no menu, and without depending on which profile was used last in another
tab.

The search walks up from the current directory and stops at the repository root,
so the .ocp at the root applies to the whole project. Commit it to share the
profile with your team, or add it to .gitignore to keep it to yourself.

With no arguments, it shows the binding in effect.`

func newBindCmd(env *Env) *cobra.Command {
	var remove bool

	cmd := &cobra.Command{
		Use:   "bind [profile]",
		Short: "Tie the current directory to a profile",
		Long:  bindLong,
		Example: `  ocp bind backend     # this project opens with the backend profile
  ocp bind             # show the binding in effect
  ocp bind --rm        # remove this directory's binding`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd := env.Cwd()
			if cwd == "" {
				return fmt.Errorf("could not determine the current directory")
			}
			out := cmd.OutOrStdout()

			if remove {
				if len(args) > 0 {
					return fmt.Errorf("--rm takes no profile name")
				}
				path, err := profile.RemoveBinding(cwd)
				if err != nil {
					return err
				}
				if path == "" {
					return fmt.Errorf("there is no binding in %s", cwd)
				}
				fmt.Fprintf(out, "binding removed (%s)\n", path)
				return nil
			}

			if len(args) == 0 {
				binding, err := profile.FindBinding(cwd)
				if err != nil {
					return err
				}
				if binding == nil {
					fmt.Fprintf(out, "no binding starting from %s\n", cwd)
					fmt.Fprintf(out, "create one with: ocp bind <profile>\n")
					return nil
				}
				fmt.Fprintf(out, "%s\t%s\n", binding.Name, binding.Path)
				if !env.Store.Exists(binding.Name) {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"ocp: warning: profile %q no longer exists\n", binding.Name)
				}
				return nil
			}

			// Binding to a profile that does not exist would be a mistake only
			// discovered the next time somebody opened the project.
			if _, err := env.Store.Resolve(args[0]); err != nil {
				return err
			}
			path, err := profile.WriteBinding(cwd, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s bound to profile %q (%s)\n", cwd, args[0], path)
			return nil
		},
	}
	cmd.Flags().BoolVar(&remove, "rm", false, "remove the current directory's binding")
	return cmd
}
