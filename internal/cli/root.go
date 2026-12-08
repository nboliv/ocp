package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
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

The first token is always a command: "ocp open <profile> [args...]" opens
opencode with that profile, and the other commands manage the profiles.

With no command at all, ocp does what "ocp open" does with no profile: it uses
the project binding (.ocp), then OCP_PROFILE, and only then shows a menu.`

const openLong = `Open opencode with a profile.

With no profile, it uses the project binding (.ocp), then OCP_PROFILE, and only
then shows a menu to pick the profile.

Everything after the profile name goes straight to opencode, untouched.

ocp's own flags, before the profile name:
  --shared      add the profile to the global configuration, with no shadow HOME
  --strict      ignore skills and config opencode would find walking up from the cwd
  --no-rename   do not rename the window after the profile`

// NewRootCmd assembles the root command and every subcommand.
//
// The root and "open" use DisableFlagParsing so that "ocp open <profile>
// --opencode-flag" passes the flags along without cobra trying to interpret
// them.
func NewRootCmd(env *Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ocp <command> [args...]",
		Short: "OpenCode profile manager",
		Long:  rootLong,
		Example: `  ocp                          # pick a profile interactively
  ocp open backend             # open opencode with the backend profile
  ocp open backend --model x   # pass arguments through to opencode
  ocp list                     # list the profiles`,
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.ArbitraryArgs,
		ValidArgsFunction:     completeRoot,
		// The suggestion is ours to print, in unknownCommand, so the distance
		// has to be set here: cobra only fills it in on its own error path.
		SuggestionsMinimumDistance: 2,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRoot(cmd, env, args)
		},
	}

	cmd.AddCommand(
		newOpenCmd(env),
		newActivateCmd(env),
		newInstallCmd(env),
		newListCmd(env),
		newNewCmd(env),
		newImportCmd(env),
		newExportCmd(env),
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

// completeRoot leaves the first position to cobra, which completes the
// commands. A profile name is no longer a valid first token, so nothing is
// added here; profiles complete after "open".
func completeRoot(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveNoFileComp
}

// runRoot handles the invocation that carries no command. A bare "ocp" is
// "ocp open" with no profile, and anything else in the first position is a
// mistake worth naming.
func runRoot(cmd *cobra.Command, env *Env, args []string) error {
	rest, done, err := parseRootFlags(cmd, args)
	if err != nil {
		return err
	}
	if done {
		return nil
	}
	if len(rest) > 0 {
		return unknownCommand(cmd, rest[0])
	}
	return runOpen(cmd, env, nil)
}

// unknownCommand is the whole point of the grammar: the first token names a
// command, so a token that names none is an error — not a profile.
func unknownCommand(cmd *cobra.Command, name string) error {
	msg := fmt.Sprintf("unknown command %q", name)
	if suggestion := closestCommand(cmd.SuggestionsFor(name), name); suggestion != "" {
		msg += fmt.Sprintf(" — did you mean %q?", suggestion)
	}
	return errors.New(msg + ` — run "ocp --help" to see the commands`)
}

// closestCommand picks the suggestion with the fewest edits. Cobra returns its
// candidates in registration order, which is not what a person expects: "shw"
// has both "new" (two edits) and "show" (one).
func closestCommand(candidates []string, typed string) string {
	best := ""
	bestDistance := 0
	for _, c := range candidates {
		if d := editDistance(typed, c); best == "" || d < bestDistance {
			best, bestDistance = c, d
		}
	}
	return best
}

// editDistance is the Levenshtein distance between a and b, one row at a time.
// It ignores case, like the threshold that produced the candidates: command
// names are ASCII, so counting bytes is enough.
func editDistance(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func newOpenCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:   "open [profile] [opencode args...]",
		Short: "Open opencode with a profile",
		Long:  openLong,
		Example: `  ocp open backend              # open opencode with the backend profile
  ocp open backend --model x    # pass arguments through to opencode
  ocp open --shared backend     # no shadow HOME`,
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.ArbitraryArgs,
		ValidArgsFunction:     completeOpen,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOpen(cmd, env, args)
		},
	}
}

// completeOpen suggests profiles while the line carries only ocp's own flags.
// Once the profile is there, everything after it belongs to opencode, so the
// shell falls back to its own completion.
func completeOpen(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return nil, cobra.ShellCompDirectiveDefault
		}
	}
	return ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
}

// cliFlag is one of ocp's own flags, which the commands that launch opencode
// parse by hand because DisableFlagParsing hands them the raw arguments and
// cobra therefore cannot report them.
type cliFlag struct {
	names []string
	// terminal stops the scan: help and version do not take a profile.
	terminal bool
	apply    func(cmd *cobra.Command, opts *launch.Options, rename *bool) error
}

// rootFlags is the one place that knows which flags the root accepts before the
// command. scripts/check-docs reads the same table to validate what the
// documentation claims, instead of keeping a second copy that would drift.
var rootFlags = []cliFlag{
	{
		names:    []string{"-h", "--help"},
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
}

// launchFlags is the same table for the launch command, where the flags come
// before the profile name.
var launchFlags = []cliFlag{
	{
		names:    []string{"-h", "--help"},
		terminal: true,
		apply:    func(cmd *cobra.Command, _ *launch.Options, _ *bool) error { return cmd.Help() },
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

// RootFlags lists every flag name the root accepts before the command.
func RootFlags() []string { return flagNames(rootFlags) }

// LaunchFlags lists every flag name the launch command accepts before the
// profile name.
func LaunchFlags() []string { return flagNames(launchFlags) }

func flagNames(table []cliFlag) []string {
	var names []string
	for _, f := range table {
		names = append(names, f.names...)
	}
	return names
}

func lookupFlag(table []cliFlag, arg string) (cliFlag, bool) {
	for _, f := range table {
		if slices.Contains(f.names, arg) {
			return f, true
		}
	}
	return cliFlag{}, false
}

func parseRootFlags(cmd *cobra.Command, args []string) (rest []string, done bool, err error) {
	return scanFlags(cmd, args, rootFlags, nil, nil)
}

func parseLaunchFlags(cmd *cobra.Command, args []string, opts *launch.Options, rename *bool) (rest []string, done bool, err error) {
	return scanFlags(cmd, args, launchFlags, opts, rename)
}

// scanFlags consumes ocp's own flags from the front of args and returns what is
// left to interpret as the profile and its arguments. done means the flag
// handled the whole invocation, so the caller stops.
func scanFlags(cmd *cobra.Command, args []string, table []cliFlag, opts *launch.Options, rename *bool) (rest []string, done bool, err error) {
	for len(args) > 0 {
		if f, ok := lookupFlag(table, args[0]); ok {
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
			return nil, false, unknownFlag(cmd, args[0])
		}
		break
	}
	return args, false, nil
}

// unknownFlag explains the two ways a flag can be in the wrong place: ocp's own
// flags come before the profile name, opencode's after it.
func unknownFlag(cmd *cobra.Command, flag string) error {
	if cmd.Name() != "open" {
		if _, ok := lookupFlag(launchFlags, flag); ok {
			return fmt.Errorf("unknown flag %q for %q — it belongs to \"ocp open\", before the profile name", flag, cmd.Name())
		}
	}
	return fmt.Errorf("unknown flag %q — opencode's flags go after the profile name, e.g. \"ocp open <profile> %s\"", flag, flag)
}

func runOpen(cmd *cobra.Command, env *Env, args []string) error {
	opts := launch.OptionsFromEnv()
	rename := true
	args, done, err := parseLaunchFlags(cmd, args, &opts, &rename)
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
