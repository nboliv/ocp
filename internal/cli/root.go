package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/term"
)

const rootLong = `ocp manages multiple OpenCode configuration profiles.

Each profile is a directory holding the complete configuration of one usage
context (opencode.json, agent/*.md, skills/<name>/SKILL.md, plugin/*.js|ts).
Activating a profile means running opencode with OPENCODE_CONFIG_DIR pointing
at it.

With no arguments, ocp uses the project binding (.ocp), then OCP_PROFILE, and
only then shows a menu to pick the profile.
With a profile name, it opens opencode directly, passing the remaining
arguments along.

ocp's own flags, before the profile name:
  --shared      add the profile to the global configuration, with no shadow HOME
  --strict      ignore skills and config opencode would find walking up from the cwd
  --no-rename   do not rename the window after the profile`

// NewRootCmd assembles the root command and every subcommand.
//
// The root uses DisableFlagParsing so that "ocp <profile> --opencode-flag"
// passes the flags along without cobra trying to interpret them.
func NewRootCmd(env *Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ocp [profile] [opencode args...]",
		Short: "OpenCode profile manager",
		Long:  rootLong,
		Example: `  ocp                      # pick a profile interactively
  ocp backend              # open opencode with the backend profile
  ocp backend --model x    # pass arguments through to opencode
  ocp list                 # list the profiles`,
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.ArbitraryArgs,
		ValidArgsFunction:     completeRoot,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRoot(cmd, env, args)
		},
	}

	cmd.AddCommand(
		newActivateCmd(env),
		newInstallCmd(env),
		newListCmd(env),
		newNewCmd(env),
		newImportCmd(env),
		newCloneCmd(env),
		newMoveCmd(env),
		newRemoveCmd(env),
		newClearCmd(env),
		newBindCmd(env),
		newCurrentCmd(env),
		newPathCmd(env),
		newShowCmd(env),
		newDoctorCmd(env),
		newCleanupCmd(env),
		newExecCmd(env),
	)
	for _, k := range profile.AllKinds {
		cmd.AddCommand(newKindCmd(env, k))
	}
	return cmd
}

// completeRoot suggests the profiles in the first position. The subcommands are
// added by cobra itself. From the second argument on everything is passed to
// opencode, so we fall back to file completion.
func completeRoot(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveDefault
	}
	return ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
}

// rootFlag is one of ocp's own flags, which the root parses by hand because
// DisableFlagParsing hands it the raw arguments and cobra therefore cannot
// report them.
type rootFlag struct {
	names []string
	// terminal stops the scan: help and version do not take a profile.
	terminal bool
	apply    func(cmd *cobra.Command, opts *launch.Options, rename *bool) error
}

// rootFlags is the one place that knows which flags the root accepts before
// the profile name. scripts/check-docs reads the same table to validate what
// the documentation claims, instead of keeping a second copy that would drift.
var rootFlags = []rootFlag{
	{
		names:    []string{"-h", "--help", "help"},
		terminal: true,
		apply:    func(cmd *cobra.Command, _ *launch.Options, _ *bool) error { return cmd.Help() },
	},
	{
		names:    []string{"-v", "--version"},
		terminal: true,
		apply: func(cmd *cobra.Command, _ *launch.Options, _ *bool) error {
			fmt.Fprintf(cmd.OutOrStdout(), "ocp %s\n", cmd.Root().Version)
			return nil
		},
	},
	{
		names: []string{"--shared", "--shared-home"},
		apply: func(_ *cobra.Command, opts *launch.Options, _ *bool) error {
			opts.Shared = true
			return nil
		},
	},
	{
		names: []string{"--strict"},
		apply: func(_ *cobra.Command, opts *launch.Options, _ *bool) error {
			opts.Strict = true
			return nil
		},
	},
	{
		names: []string{"--no-rename"},
		apply: func(_ *cobra.Command, _ *launch.Options, rename *bool) error {
			*rename = false
			return nil
		},
	},
}

// RootFlags lists every flag name the root accepts before the profile name.
func RootFlags() []string {
	var names []string
	for _, f := range rootFlags {
		names = append(names, f.names...)
	}
	return names
}

func lookupRootFlag(arg string) (rootFlag, bool) {
	for _, f := range rootFlags {
		for _, name := range f.names {
			if name == arg {
				return f, true
			}
		}
	}
	return rootFlag{}, false
}

// parseRootFlags consumes ocp's own flags from the front of args and returns
// what is left to interpret as the profile and its arguments. done means the
// flag handled the whole invocation, so the caller stops.
func parseRootFlags(cmd *cobra.Command, args []string, opts *launch.Options, rename *bool) (rest []string, done bool, err error) {
	for len(args) > 0 {
		if f, ok := lookupRootFlag(args[0]); ok {
			if err := f.apply(cmd, opts, rename); err != nil {
				return nil, true, err
			}
			if f.terminal {
				return nil, true, nil
			}
			args = args[1:]
			continue
		}
		if strings.HasPrefix(args[0], "-") {
			return nil, false, fmt.Errorf("unknown flag %q — use \"ocp <profile> %s\" to pass it to opencode", args[0], args[0])
		}
		break
	}
	return args, false, nil
}

func runRoot(cmd *cobra.Command, env *Env, args []string) error {
	opts := launch.OptionsFromEnv()
	rename := true
	args, done, err := parseRootFlags(cmd, args, &opts, &rename)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	opts.WindowTitle = rename
	var name string
	var rest []string
	if len(args) == 0 {
		picked, err := selectProfile(cmd, env)
		if err != nil {
			return err
		}
		name = picked
	} else {
		name = args[0]
		rest = args[1:]
	}

	dir, err := env.Store.Resolve(name)
	if err != nil {
		return err
	}
	if err := env.Store.SetCurrent(name); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "ocp: warning: could not record the current profile: %v\n", err)
	}

	bin, err := launch.LookBinFor(env.Store, name)
	if err != nil {
		return err
	}
	// Resolve the engine once, from the binary that will actually run: a V2
	// binary without a pin must not be treated as V1. Skipping V2 handling
	// would let the machine-wide V2 server serve the profile the global
	// agents and skills. "ocp doctor" reports a pin that contradicts the
	// binary.
	opts.Engine = launch.EngineFor(env.Store, name, bin)
	if opts.Shared && opts.Engine == profile.EngineV2 {
		fmt.Fprintln(cmd.ErrOrStderr(), "ocp: warning: V2 does not document OPENCODE_CONFIG_DIR; --shared config discovery is unverified")
		if opts.StrictFor(env.Store, name) {
			fmt.Fprintln(cmd.ErrOrStderr(), "ocp: warning: V2 does not document external-skill suppression; global skills may remain visible with --shared")
		}
	}
	envVars, err := launch.Environ(env.Store, name, dir, env.RealHome(), opts)
	if err != nil {
		return err
	}
	launch.WarnCwdLeak(cmd.ErrOrStderr(), env.Cwd(), env.RealHome(),
		opts.Shared, opts.StrictFor(env.Store, name))
	term.RenameWindow(cmd.OutOrStdout(), name, rename)
	return env.Launcher.Launch(bin, rest, envVars)
}

// selectProfile picks the profile when the command came without a name.
//
// The precedence (project binding, OCP_PROFILE, last used) lives in
// profile.Select, because the doctor asks the same question to diagnose what
// would happen here. What belongs to the launch stays here: pointing at a
// profile that does not exist is an error, and the last used one only counts as
// the menu's default — whoever opened another tab yesterday does not get to
// decide what opens today without a pair of eyes on it.
func selectProfile(cmd *cobra.Command, env *Env) (string, error) {
	sel, err := env.Store.Select(env.Cwd())
	if err != nil {
		return "", err
	}

	switch sel.Source {
	case profile.SourceBinding, profile.SourceEnv:
		if !env.Store.Exists(sel.Name) {
			return "", fmt.Errorf("%s points at profile %q, which does not exist",
				sel.Origin(), sel.Name)
		}
		if sel.Source == profile.SourceBinding {
			fmt.Fprintf(cmd.ErrOrStderr(), "ocp: profile %q (binding in %s)\n",
				sel.Name, sel.Path)
		}
		return sel.Name, nil
	}
	return pickProfile(env.Store, cmd.InOrStdin(), cmd.OutOrStdout())
}

// pickProfile shows a numbered menu and returns the chosen profile.
func pickProfile(store *profile.Store, in io.Reader, out io.Writer) (string, error) {
	if interactive(in, out) {
		return pickProfilePrompt(store, in, out)
	}
	names, err := store.List()
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no profiles in %s — create one with: ocp new <profile>", store.Root)
	}

	current, _ := store.Current()
	fmt.Fprintf(out, "Profiles in %s:\n", store.Root)
	for i, n := range names {
		marker := " "
		if n == current {
			marker = "*"
		}
		fmt.Fprintf(out, " %s %2d) %s\n", marker, i+1, n)
	}
	if current != "" {
		fmt.Fprintf(out, "\nChoose [1-%d] (enter = %s): ", len(names), current)
	} else {
		fmt.Fprintf(out, "\nChoose [1-%d]: ", len(names))
	}

	line, err := io.ReadAll(in)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	choice := strings.TrimSpace(string(line))

	if choice == "" {
		if current != "" && store.Exists(current) {
			return current, nil
		}
		return "", errors.New("no profile chosen")
	}
	if n, convErr := strconv.Atoi(choice); convErr == nil {
		if n < 1 || n > len(names) {
			return "", fmt.Errorf("choice %d out of range [1-%d]", n, len(names))
		}
		return names[n-1], nil
	}
	// It also accepts the name typed directly.
	for _, n := range names {
		if n == choice {
			return n, nil
		}
	}
	return "", fmt.Errorf("invalid choice: %q", choice)
}
