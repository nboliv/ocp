package launch

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
	"github.com/nboliv/ocp/internal/xdg"
)

// EnvSharedHome turns isolation off and goes back to the old behaviour, where
// the profile merely adds itself to the global configuration.
const EnvSharedHome = "OCP_SHARED_HOME"

// EnvStrict turns strict mode on for every profile, without having to mark them
// one by one. Equivalent to passing --strict on every launch.
const EnvStrict = "OCP_STRICT"

// EnvNoCwdWarning silences the working-directory warning, for those who know
// about the leak and work inside their home anyway.
const EnvNoCwdWarning = "OCP_NO_CWD_WARNING"

// Options are the decisions taken on the command line (or in the environment)
// that change how the profile is opened.
type Options struct {
	// Shared turns the shadow HOME off: the profile becomes a layer on top of
	// the global configuration, the way it was before isolation existed.
	Shared bool
	// Strict closes the working-directory gap, ignoring the skills and the
	// configuration OpenCode would find walking up from the cwd. It adds to the
	// profile marker, never replaces it.
	Strict bool
}

// OptionsFromEnv returns the options enabled by environment variable, which the
// commands then combine with the flags.
func OptionsFromEnv() Options {
	return Options{
		Shared: os.Getenv(EnvSharedHome) != "",
		Strict: os.Getenv(EnvStrict) != "",
	}
}

// StrictFor reports whether the profile will be opened in strict mode, adding
// what came from the command line to what is marked on the profile itself.
func (o Options) StrictFor(store *profile.Store, name string) bool {
	return o.Strict || store.Strict(name)
}

// Environ builds the environment opencode will be run with.
//
// In isolated mode (the default) it builds a shadow HOME: only the profile is
// seen as OpenCode configuration, and global agents/skills/plugins are left
// out. In shared mode it only sets OPENCODE_CONFIG_DIR, which adds the profile
// to the global configuration instead of replacing it.
func Environ(store *profile.Store, name, profileDir, realHome string, opts Options) ([]string, error) {
	// OPENCODE_PROFILE changes nothing in OpenCode: it is there so the profile
	// can identify itself in plugins, statuslines and the shell prompt.
	base := xdg.Set(os.Environ(), profile.EnvProfile, name)

	// Strict mode is orthogonal to the shadow HOME: one closes what OpenCode
	// looks for starting at $HOME, the other what it looks for walking up from
	// the cwd. That is why it applies in both modes.
	if opts.StrictFor(store, name) {
		for _, v := range profile.StrictEnv {
			base = xdg.Set(base, v.Key, v.Value)
		}
	}

	// Data isolation is orthogonal to HOME isolation too: it applies in both
	// modes, because whoever marked the profile wants a separate account either
	// way.
	dataHome := ""
	if store.DataIsolated(name) {
		var err error
		if dataHome, err = store.EnsureDataDir(name); err != nil {
			return nil, err
		}
	}

	if opts.Shared {
		base = xdg.Set(base, profile.EnvConfigDir, profileDir)
		if dataHome != "" {
			base = xdg.Set(base, xdg.DataHome, dataHome)
		}
		return base, nil
	}

	if realHome == "" {
		return nil, errors.New("could not determine the home directory")
	}
	home, err := sandbox.Build(store.HomePath(name), realHome, profileDir)
	if err != nil {
		return nil, err
	}
	// OPENCODE_CONFIG_DIR is left out on purpose: inside the sandbox the
	// profile already *is* ~/.config/opencode, and setting it again would make
	// OpenCode load the same directory twice.
	return home.Env(base, realHome, dataHome), nil
}

// WarnCwdLeak warns on w when the working directory makes OpenCode scan the
// real home as if it were the project — the gap the shadow HOME does not close,
// because that search is anchored on the cwd and not on $HOME.
//
// Strict mode closes exactly that gap, so it silences the warning.
//
// An empty cwd or realHome silences the warning: it is an extra, and must never
// block the launch just because it does not know where it is.
func WarnCwdLeak(w io.Writer, cwd, realHome string, shared, strict bool) {
	if shared || strict || os.Getenv(EnvNoCwdWarning) != "" {
		// In shared mode there is no isolation to poke a hole in.
		return
	}
	if cwd == "" || realHome == "" {
		return
	}
	if leak := sandbox.CheckCwd(cwd, realHome); leak != nil {
		fmt.Fprint(w, leak.Warning())
		fmt.Fprintf(w, "ocp: or open it in strict mode: ocp --strict <profile>\n")
	}
}
