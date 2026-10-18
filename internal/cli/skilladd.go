package cli

// "ocp skills add" — bringing a global skill into a profile.
//
// A profile is isolated, so the skills the machine already has are invisible
// inside it. This command copies one (or several) from the global roots the
// shadow HOME hides into <profile>/skills/, where "ocp skills" manages them.
// The domain — discovery, resolution, copy — is package profile; here is the
// command, the picker and the sentences.

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// globalSkillRoots are the global roots a shadow HOME hides: the four places
// OpenCode — and the agents that share the convention — read skills from. They
// mirror the entries of sandbox.Isolated, with the skill directory one level
// under each root (the profile's own .agents is a target of the sandbox, never
// a source here).
func globalSkillRoots(home string) []string {
	if home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".config", "opencode"),
		filepath.Join(home, ".opencode"),
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".agents"),
	}
}

func newSkillAddCmd(env *Env) *cobra.Command {
	var (
		from  string
		force bool
	)

	cmd := &cobra.Command{
		Use:   "add <profile> [name...]",
		Short: "Copy a global skill into a profile",
		Long: "Copies one or more skills from the global roots a profile cannot see\n" +
			"(~/.config/opencode, ~/.opencode, ~/.claude, ~/.agents) into the\n" +
			"profile's skills/, where \"ocp skills\" lists and removes them.\n\n" +
			"A skill is identified by its directory name; the frontmatter \"name:\" is\n" +
			"accepted too. When the same name exists in more than one root the command\n" +
			"refuses to guess: pick one with --from <path>, the path it prints.\n\n" +
			"With no name and a terminal, it offers a picker. A skill the profile\n" +
			"already has is left untouched unless --force replaces it.",
		Example: `  ocp skills add backend graphify
  ocp skills add backend graphify --from ~/.claude/skills/graphify
  ocp skills add backend --force graphify`,
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, names := args[0], args[1:]
			dir, err := env.Store.Resolve(name)
			if err != nil {
				return err
			}
			if from != "" && len(names) > 0 {
				return errors.New("--from selects one skill; do not pass a name with it")
			}

			roots := globalSkillRoots(env.RealHome())
			candidates, err := profile.ResolveSkills(roots, names, from)
			if err != nil {
				return err
			}

			// No name and no source: the picker when there is a terminal, a
			// clear message when there is not — never a prompt against a pipe.
			if len(names) == 0 && from == "" {
				if len(candidates) == 0 {
					return fmt.Errorf("no skills found in the global roots: %s", strings.Join(roots, ", "))
				}
				if !interactive(cmd.InOrStdin(), cmd.OutOrStdout()) {
					return fmt.Errorf("give the skill to add — e.g.: ocp skills add %s <name>\navailable: %s",
						name, strings.Join(profile.CandidateNames(candidates), ", "))
				}
				if candidates, err = pickSkillsPrompt(cmd.InOrStdin(), cmd.OutOrStdout(), candidates); err != nil {
					return err
				}
				if len(candidates) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "no skills selected")
					return nil
				}
			}

			results, err := profile.AddSkills(dir, candidates, force)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, r := range results {
				if r.Skipped {
					fmt.Fprintf(out, "skipped %s: %s already exists (use --force to replace it)\n",
						r.Name, r.Dest)
					continue
				}
				fmt.Fprintf(out, "added %s: %s -> %s\n", r.Name, r.Source, r.Dest)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "",
		"the skill directory to copy, when a name exists in more than one root")
	cmd.Flags().BoolVarP(&force, "force", "f", false,
		"replace the skill if the profile already has it")
	return cmd
}

// skillLabel is one picker row: "name (source)". One row per source, so a
// collided name appears once per root and the user picks the copy to keep.
func skillLabel(c profile.Candidate) string {
	return fmt.Sprintf("%s (%s)", c.Name, c.Dir)
}

// pickSkillsPrompt shows the candidates and returns the chosen ones. It reads
// the same candidate set the non-interactive path resolved.
func pickSkillsPrompt(in io.Reader, out io.Writer, candidates []profile.Candidate) ([]profile.Candidate, error) {
	byDir := make(map[string]profile.Candidate, len(candidates))
	options := make([]huh.Option[string], 0, len(candidates))
	for _, c := range candidates {
		byDir[c.Dir] = c
		options = append(options, huh.NewOption(skillLabel(c), c.Dir))
	}

	var selected []string
	form := huh.NewForm(huh.NewGroup(
		huh.NewMultiSelect[string]().
			Title("Choose the skills to add").
			Options(options...).
			Height(10).
			Value(&selected),
	)).WithInput(in).WithOutput(out).WithTheme(ocpTheme)
	if err := form.Run(); err != nil {
		return nil, err
	}

	chosen := make([]profile.Candidate, 0, len(selected))
	for _, dir := range selected {
		chosen = append(chosen, byDir[dir])
	}
	return chosen, nil
}
