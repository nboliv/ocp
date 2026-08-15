// Package cli assembles ocp's commands: what each one does, what it accepts
// and how it reports the result.
//
// It sits outside cmd/ so it can be tested as a package — the tests that
// exercise "ocp rm", "ocp doctor" and the completions live here, next to the
// code, and cmd/ocp/main.go keeps only what the binary alone does: read the
// build version and return the exit code.
package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// Env groups the dependencies the commands need, so that tests can swap the
// Store, the Launcher and the place ocp thinks it is running from.
//
// Getwd and Home are fields, rather than direct calls to os.Getwd and
// os.UserHomeDir, because the working directory and $HOME are process-global
// state: describing them is cheaper — and safer in parallel tests — than
// changing them. An Env without them is still valid and talks to the real
// system.
type Env struct {
	Store    *profile.Store
	Launcher launch.Launcher
	Getwd    func() (string, error)
	Home     func() (string, error)
}

// NewEnv builds the default Env from the process environment.
func NewEnv() (*Env, error) {
	store, err := profile.Open()
	if err != nil {
		return nil, err
	}
	return &Env{
		Store:    store,
		Launcher: launch.ExecLauncher{},
		Getwd:    os.Getwd,
		Home:     os.UserHomeDir,
	}, nil
}

// Cwd returns the working directory, or "" when there is no readable one. The
// caller decides what to do without it — usually, to hold its opinion.
func (e *Env) Cwd() string {
	dir, err := e.getwd()
	if err != nil {
		return ""
	}
	return dir
}

// RealHome returns the real home, or "" when the system does not report it.
func (e *Env) RealHome() string {
	home, err := e.home()
	if err != nil {
		return ""
	}
	return home
}

func (e *Env) getwd() (string, error) {
	if e.Getwd != nil {
		return e.Getwd()
	}
	return os.Getwd()
}

func (e *Env) home() (string, error) {
	if e.Home != nil {
		return e.Home()
	}
	return os.UserHomeDir()
}

// CompleteProfiles is the ValidArgsFunction used by the commands that take a
// profile name. It reads the directories in $OCP_PROFILES_DIR at run time.
func CompleteProfiles(maxArgs int) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if maxArgs >= 0 && len(args) >= maxArgs {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// ProfileNames returns the profiles starting with prefix. Errors are silent:
// completion must never pollute the shell.
func ProfileNames(prefix string) []string {
	store, err := profile.Open()
	if err != nil {
		return nil
	}
	names, err := store.List()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	return out
}
