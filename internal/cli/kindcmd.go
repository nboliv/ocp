package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"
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

// newKindRemoveCmd assembles "ocp <kind> rm <profile> [name...]".
//
// The interaction follows "ocp skills add": names work without a terminal, a
// picker appears when there is none to go by and both ends are a TTY, and the
// deletion itself follows the destructive protocol in confirm.go — the same
// every other removal uses, confirmation and flags included.
func newKindRemoveCmd(env *Env, k profile.Kind) *cobra.Command {
	t := textFor(k)

	var (
		force  bool
		dryRun bool
	)

	cmd := &cobra.Command{
		Use:     "rm <profile> [name...]",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove " + t.plural + " from a profile",
		Long: fmt.Sprintf(
			"Removes %s from a profile by frontmatter name or by file name.\n"+
				"No %s is removed if any of the names does not exist.\n\n"+
				"With no name and a terminal, it offers a picker. Every removal asks\n"+
				"for a confirmation; -f skips it. Without a terminal, pass -f too: the\n"+
				"confirmation would otherwise read an end of input, count as no, and\n"+
				"delete nothing.",
			t.plural, t.singular),
		Example: fmt.Sprintf(
			"  ocp %s rm backend <name>\n"+
				"  ocp %s rm backend <name> -f\n"+
				"  ocp %s rm backend --dry-run",
			k.CLIName(), k.CLIName(), k.CLIName()),
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeKindRemove(env, k),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}

			// Resolve what goes away before asking anything: a missing name
			// fails the command here, with nothing asked and nothing deleted.
			var targets []profile.Entry
			if len(args) > 1 {
				targets, err = profile.ResolveEntries(dir, k, args[1:])
				if err != nil {
					// The domain returns which names were missing; the
					// sentence is ours.
					return describe(err)
				}
			} else {
				if targets, err = chooseEntries(cmd, args[0], dir, k, t); err != nil {
					return err
				}
				if len(targets) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "no %s selected\n", t.plural)
					return nil
				}
			}

			paths := make([]string, 0, len(targets))
			for _, e := range targets {
				paths = append(paths, e.Path)
			}
			op := destructive{
				Targets: paths,
				DryRun:  dryRun,
				Force:   force,
				Header: func(n int, hypothetical bool) string {
					verb := "will be deleted"
					if hypothetical {
						verb = "would be deleted"
					}
					return fmt.Sprintf("%d %s from %q %s:", n,
						pluralize(n, t.singular, t.plural), args[0], verb)
				},
			}
			ok, err := op.confirm(cmd)
			if err != nil || !ok {
				return err
			}

			removed, err := profile.RemoveEntries(targets)
			if err != nil {
				return err
			}
			for _, path := range removed {
				fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", path)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s removed from %q\n",
				t.n(len(removed)), args[0])
			return nil
		},
	}
	addDestructiveFlags(cmd, &force, &dryRun)
	return cmd
}

// chooseEntries resolves what "ocp <kind> rm <profile>" removes when it has no
// name to go by: the picker when both ends are a terminal, an error naming
// what exists when they are not. It is a variable only so that the tests can
// stand in for the picker — huh needs a terminal, and the flow that follows a
// choice (an empty selection, the confirmation, the deletion) is worth
// exercising for real; the default is the whole real path.
var chooseEntries = chooseEntriesPrompt

func chooseEntriesPrompt(cmd *cobra.Command, profileName, dir string, k profile.Kind, t kindText) ([]profile.Entry, error) {
	entries, err := profile.List(dir, k)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no %s in this profile", t.plural)
	}
	// No terminal means no picker: never a prompt against a pipe.
	if !interactive(cmd.InOrStdin(), cmd.OutOrStdout()) {
		return nil, fmt.Errorf("give the %s to remove — e.g.: ocp %s rm %s <name>\navailable: %s",
			t.plural, k.CLIName(), profileName, entryNames(entries))
	}
	return pickEntriesPrompt(cmd.InOrStdin(), cmd.OutOrStdout(), entries, dir, t.plural)
}

// pickEntriesPrompt shows the profile's entries and returns the chosen ones.
// The rows are keyed on Entry.Path, not Entry.Name: two entries can share a
// frontmatter name, and the picker must offer — and delete — one row per entry.
func pickEntriesPrompt(in io.Reader, out io.Writer, entries []profile.Entry, profileDir, plural string) ([]profile.Entry, error) {
	byPath := make(map[string]profile.Entry, len(entries))
	options := make([]huh.Option[string], 0, len(entries))
	for _, e := range entries {
		byPath[e.Path] = e
		options = append(options, huh.NewOption(entryLabel(e, profileDir), e.Path))
	}

	var selected []string
	form := huh.NewForm(huh.NewGroup(
		huh.NewMultiSelect[string]().
			Title("Choose the " + plural + " to remove").
			Options(options...).
			Height(10).
			Value(&selected),
	)).WithInput(in).WithOutput(out).WithTheme(ocpTheme)
	if err := form.Run(); err != nil {
		return nil, err
	}

	chosen := make([]profile.Entry, 0, len(selected))
	for _, path := range selected {
		chosen = append(chosen, byPath[path])
	}
	return chosen, nil
}

// entryLabel is one picker row: the name and the listing's second column, so
// the picker and "ocp <kind>" read the same. An em dash, because the detail may
// itself be parenthesized ("(no description)").
func entryLabel(e profile.Entry, profileDir string) string {
	return e.Name + " — " + detail(e, profileDir)
}

// entryNames lists what the profile has, for the error that replaces the
// picker when there is no terminal to run it on.
func entryNames(entries []profile.Entry) string {
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return strings.Join(names, ", ")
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
