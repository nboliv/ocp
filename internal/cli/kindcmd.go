package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// newKindCmd assembles "ocp <kind> <profile>" (the listing) with the
// "ocp <kind> rm <profile> <name>..." subcommand hanging off it.
//
// The whole command comes out of the kind's spec (profile) and its labels
// (text.go): a new kind in profile.AllKinds gets "ocp <kind>" and
// "ocp <kind> rm" without a line being written here.
func newKindCmd(env *Env, k profile.Kind) *cobra.Command {
	t := textFor(k)

	var asJSON bool

	cmd := &cobra.Command{
		Use:               k.CLIName() + " <profile>",
		Short:             "List a profile's " + t.plural,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			entries, err := profile.List(dir, k)
			if err != nil {
				return err
			}
			return render(cmd, asJSON, entriesView{kind: k, profileDir: dir, entries: entries})
		},
	}

	addJSONFlag(cmd, &asJSON)
	cmd.AddCommand(newKindRemoveCmd(env, k))
	// Importing a machine-wide skill is the skills kind's own problem: the
	// other kinds have the same hole but no equivalent command asks to fill it.
	if k == profile.KindSkill {
		cmd.AddCommand(newSkillAddCmd(env))
	}
	return cmd
}

// newKindRemoveCmd assembles "ocp <kind> rm <profile> <name>...".
func newKindRemoveCmd(env *Env, k profile.Kind) *cobra.Command {
	t := textFor(k)

	return &cobra.Command{
		Use:     "rm <profile> <name>...",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove " + t.plural + " from a profile",
		Long: fmt.Sprintf(
			"Removes %s from a profile by frontmatter name or by file name.\n"+
				"No %s is removed if any of the names does not exist.",
			t.plural, t.singular),
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: completeKindRemove(env, k),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			removed, err := profile.Remove(dir, k, args[1:])
			if err != nil {
				// The domain returns which names were missing; the sentence is
				// ours.
				return describe(err)
			}
			for _, path := range removed {
				fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", path)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s removed from %q\n",
				t.n(len(removed)), args[0])
			return nil
		},
	}
}

// completeKindRemove completes the profile in the first argument and the names
// of that profile's items in the following ones.
func completeKindRemove(env *Env, k profile.Kind) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
		}
		dir, err := env.Store.Resolve(args[0])
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		entries, err := profile.List(dir, k)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		chosen := make(map[string]bool, len(args)-1)
		for _, a := range args[1:] {
			chosen[a] = true
		}
		var out []string
		for _, e := range entries {
			if !chosen[e.Name] && strings.HasPrefix(e.Name, toComplete) {
				out = append(out, e.Name)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

// detail is the second column of the listing: the description when there is
// one. Plugins have no frontmatter, so they show the file's relative path.
func detail(e profile.Entry, profileDir string) string {
	if e.Kind == profile.KindSkill && !e.HasManifest {
		return "(no " + profile.SkillFile + ")"
	}
	if e.Description != "" {
		return e.Description
	}
	if e.Kind == profile.KindPlugin {
		if rel, err := filepath.Rel(profileDir, e.Path); err == nil {
			return rel
		}
		return e.Path
	}
	return "(no description)"
}
