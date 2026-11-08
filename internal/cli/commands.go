package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

func newListCmd(env *Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:               "list",
		Aliases:           []string{"ls"},
		Short:             "List the available profiles",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			v, err := newListView(env.Store)
			if err != nil {
				return err
			}
			return render(cmd, asJSON, v)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func newNewCmd(env *Env) *cobra.Command {
	var opts profileOpts

	cmd := &cobra.Command{
		Use:   "new [profile]",
		Short: "Create the structure of a new profile",
		Long: "Creates <profile> with opencode.json, agent/<profile>.md, skills/, command/ and plugin/.\n\n" +
			"By default the profile shares credentials, sessions and history with the\n" +
			"real home: switching profiles changes the agents and the skills, not the\n" +
			"account. Use --isolate-data to give the profile an account and a history\n" +
			"of its own.\n\n" +
			"With no profile and a terminal, it asks the name and the options.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.validate(); err != nil {
				return err
			}
			name := first(args)
			if name == "" {
				if !interactive(cmd.InOrStdin(), cmd.OutOrStdout()) {
					return fmt.Errorf("give the profile name — e.g.: ocp new backend")
				}
				a, err := askCreateForm(cmd.InOrStdin(), cmd.OutOrStdout(),
					createAnswers{isolate: opts.isolateData, strict: opts.strict, engine: opts.engine}, false)
				if err != nil {
					return err
				}
				name, opts.isolateData, opts.strict, opts.engine = a.name, a.isolate, a.strict, a.engine
			}

			dir, err := env.Store.Create(name)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "profile %q created in %s\n", name, dir)
			fmt.Fprintf(out, "  %s/%s\n", dir, profile.ConfigFile)
			fmt.Fprintf(out, "  %s/%s/%s.md\n", dir, profile.AgentDir, name)
			// The directories come from AllKinds rather than a list here: what
			// creates them is Create, and the two lists would drift apart. The
			// agent already showed up above, with its file inside.
			for _, k := range profile.AllKinds {
				if k == profile.KindAgent {
					continue
				}
				fmt.Fprintf(out, "  %s/%s/\n", dir, k.PrimaryDir())
			}

			// A new profile is born empty: there is nowhere to inherit
			// credentials from.
			lines, err := opts.apply(env.Store, name, "")
			if err != nil {
				return err
			}
			printLines(out, "  ", lines)

			fmt.Fprintf(out, "\nopen it with: ocp open %s\n", name)
			return nil
		},
	}
	addProfileOptsFlags(cmd, &opts, false)
	return cmd
}

// first returns args[0], or "" when there are no arguments.
func first(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func newCloneCmd(env *Env) *cobra.Command {
	var opts profileOpts

	cmd := &cobra.Command{
		Use:   "clone [source] [new]",
		Short: "Copy a whole profile to a new name",
		Long: "Copies <source> into <new>, renames agent/<source>.md to\n" +
			"agent/<new>.md, and updates the frontmatter \"name:\" and the\n" +
			"\"default_agent\" in opencode.json.\n\n" +
			"The clone inherits the source's data mode: cloning an isolated profile\n" +
			"gives an isolated profile, with the source's credentials copied but not\n" +
			"its history. Use --isolate-data or --share-data to decide on the spot.\n\n" +
			"With arguments missing and a terminal, it asks for them.",
		Args:              cobra.MaximumNArgs(2),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.validate(); err != nil {
				return err
			}
			src, dst := first(args), ""
			if len(args) > 1 {
				dst = args[1]
			}
			if src == "" || dst == "" {
				if !interactive(cmd.InOrStdin(), cmd.OutOrStdout()) {
					return fmt.Errorf("give the source and the name of the clone — e.g.: ocp clone backend backend-v2")
				}
				in, out := cmd.InOrStdin(), cmd.OutOrStdout()
				if src == "" {
					picked, err := pickProfilePrompt(env.Store, in, out)
					if err != nil {
						return err
					}
					src = picked
				}
				if _, err := env.Store.Resolve(src); err != nil {
					return err
				}
				// The source's own choices seed the form, and the answer is
				// authoritative once it is shown: matching the source means
				// inheriting (no flag at all, the clone's default), differing
				// means overriding.
				isolated, strict := env.Store.DataIsolated(src), env.Store.Strict(src)
				engine := launch.Engine(env.Store, src)
				if opts.engine != "" {
					engine = opts.engine
				}
				a, err := askCreateForm(in, out, createAnswers{isolate: isolated, strict: strict, engine: engine}, false)
				if err != nil {
					return err
				}
				dst = a.name
				opts.engine = a.engine
				opts.isolateData, opts.shareData = false, false
				if a.isolate != isolated {
					opts.isolateData, opts.shareData = a.isolate, !a.isolate
				}
				opts.strict, opts.noStrict = false, false
				if a.strict != strict {
					opts.strict, opts.noStrict = a.strict, !a.strict
				}
			}

			dir, err := env.Store.Clone(src, dst)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "profile %q cloned from %q in %s\n", dst, src, dir)

			// The markers travel with the copy, so the clone of an isolated or
			// strict profile already arrives here that way. The flags exist to
			// decide differently from the source.
			srcData, err := credentialSource(env.Store, src)
			if err != nil {
				return err
			}
			lines, err := opts.apply(env.Store, dst, srcData)
			if err != nil {
				return err
			}
			printLines(out, "  ", lines)
			return nil
		},
	}
	addProfileOptsFlags(cmd, &opts, true)
	return cmd
}

func newCurrentCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:               "current",
		Short:             "Show the profile used last",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			name, err := env.Store.Current()
			if err != nil {
				return err
			}
			if name == "" {
				return fmt.Errorf("no profile used yet")
			}
			fmt.Fprintln(cmd.OutOrStdout(), name)
			return nil
		},
	}
}

func newPathCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:               "path <profile>",
		Short:             "Show the absolute path of a profile",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			return nil
		},
	}
}
