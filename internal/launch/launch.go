package launch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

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
	// WindowTitle disables V2's own title updates when ocp is assigning a
	// profile title before launch.
	WindowTitle bool
	// Engine is the profile's resolved engine, so that a caller which already
	// resolved it (and warned about a pinned mismatch) does not resolve it
	// twice. Empty means "resolve it here".
	Engine string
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

// EngineFor resolves a profile's engine from the binary at bin. An explicit
// .ocp-engine marker wins; without one the engine follows the binary, so a V2
// binary is not silently treated as V1.
//
// The distinction matters on OpenCode V2, where the configuration is loaded by
// a background server: treating a V2 profile as V1 skips the private service
// state and lets the machine-wide server serve the profile its global agents,
// skills and plugins. An empty or unreadable binary keeps the pinned default.
func EngineFor(store *profile.Store, name, bin string) string {
	if store.EnginePinned(name) || bin == "" {
		return store.Engine(name)
	}
	version, err := OpenCodeVersion(bin)
	if err != nil {
		return store.Engine(name)
	}
	if detected := EngineForVersion(version); detected != "" {
		return detected
	}
	return store.Engine(name)
}

// Engine resolves a profile's engine, looking up the binary when needed.
func Engine(store *profile.Store, name string) string {
	bin, err := LookBinFor(store, name)
	if err != nil {
		return store.Engine(name)
	}
	return EngineFor(store, name, bin)
}

// DefaultEngine resolves the engine of the binary ocp runs by default, for
// callers with no profile yet (the creation forms). It falls back to V1 when
// the binary is missing or its version is unreadable.
func DefaultEngine() string {
	bin, err := LookBin()
	if err != nil {
		return profile.EngineV1
	}
	version, err := OpenCodeVersion(bin)
	if err != nil {
		return profile.EngineV1
	}
	if detected := EngineForVersion(version); detected != "" {
		return detected
	}
	return profile.EngineV1
}

// Environ builds the environment opencode will be run with.
//
// In isolated mode (the default) it builds a shadow HOME: only the profile is
// seen as OpenCode configuration, and global agents/skills/plugins are left
// out. In shared mode it adds OPENCODE_CONFIG_DIR instead of replacing global
// config. V2 also gets a private service-state root in either mode.
func Environ(store *profile.Store, name, profileDir, realHome string, opts Options) ([]string, error) {
	// OPENCODE_PROFILE changes nothing in OpenCode: it is there so the profile
	// can identify itself in plugins, statuslines and the shell prompt.
	base := xdg.Set(os.Environ(), profile.EnvProfile, name)

	// The engine decides how much V2 handling applies; resolve it once. A V2
	// binary without a pin must not be treated as V1, or the profile would
	// attach to the machine-wide V2 server and inherit its global config.
	engine := opts.Engine
	if engine == "" {
		engine = Engine(store, name)
	}

	// Strict mode is orthogonal to the shadow HOME: one closes what OpenCode
	// looks for starting at $HOME, the other what it looks for walking up from
	// the cwd. That is why it applies in both modes. Clear any inherited
	// strict-mode variables first so a non-strict profile (or a V2 profile)
	// does not inherit them from the parent shell.
	base = xdg.Unset(base, "OPENCODE_DISABLE_EXTERNAL_SKILLS", "OPENCODE_DISABLE_PROJECT_CONFIG")
	if opts.StrictFor(store, name) {
		for _, v := range profile.StrictEnvFor(engine) {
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
		if err := configureV2(engine, store, name, &base, opts.WindowTitle); err != nil {
			return nil, err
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
	// OPENCODE_CONFIG_DIR is removed on purpose: inside the sandbox the
	// profile already *is* ~/.config/opencode, and setting it again would make
	// OpenCode load the same directory twice. Removing it also drops an
	// inherited value, which would otherwise add a global configuration
	// directory to the profile (measured on opencode 1.18.5; see
	// sandbox.Build).
	base = xdg.Unset(base, profile.EnvConfigDir)
	base = home.Env(base, realHome, dataHome)
	if err := configureV2(engine, store, name, &base, opts.WindowTitle); err != nil {
		return nil, err
	}
	return base, nil
}

func configureV2(engine string, store *profile.Store, name string, env *[]string, windowTitle bool) error {
	if engine != profile.EngineV2 {
		return nil
	}
	// The private state root stops the client from reusing the machine-wide
	// server, but not from colliding on its fixed port: the profile also needs
	// a port of its own, or its server fails to start.
	if err := store.EnsureServicePort(name, ServicePort(name)); err != nil {
		return err
	}
	stateHome := store.StatePath(name)
	if err := os.MkdirAll(stateHome, 0o700); err != nil {
		return fmt.Errorf("could not create V2 service state directory: %w", err)
	}
	*env = xdg.Set(*env, xdg.StateHome, filepath.Clean(stateHome))
	if windowTitle && xdg.Lookup(*env, "OPENCODE_CLI_CONFIG_CONTENT") == "" {
		*env = xdg.Set(*env, "OPENCODE_CLI_CONFIG_CONTENT", `{"terminal":{"title":false}}`)
	}
	return nil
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
		fmt.Fprintf(w, "ocp: or open it in strict mode: ocp open --strict <profile>\n")
	}
}
