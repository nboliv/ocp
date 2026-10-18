// Package sandbox builds the shadow HOME that isolates an OpenCode profile
// from the machine's global configuration.
//
// Why this is necessary: OPENCODE_CONFIG_DIR *adds* a configuration directory,
// it does not replace the global one. Verified with opencode 1.18.5: even with
// OPENCODE_CONFIG_DIR pointing at an empty directory, the agents in
// ~/.config/opencode and ~/.opencode still load, along with the plugins
// declared in the global opencode.json.
//
// The only knob that really moves all those roots at once is $HOME. So the
// sandbox builds a synthetic HOME that mirrors the real home through symlinks —
// so git, ssh, gh and the rest keep working — but swaps the directories
// OpenCode reads:
//
//	<shadow>/.config/opencode -> <profile>
//	<shadow>/.agents          -> <profile>/.agents
//	<shadow>/.opencode           (absent)
//	<shadow>/.claude             (absent)
//
// Data and cache still point at the real ones through XDG_DATA_HOME and
// XDG_CACHE_HOME. V1 state is shared too; launch replaces XDG_STATE_HOME for
// V2 profiles so each gets a private background service. Authentication,
// sessions and the OpenCode database remain shared unless data isolation is
// enabled — see package profile.
package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nboliv/ocp/internal/xdg"
)

// Permissions for what the sandbox creates. The shadow HOME and the .config
// inside it belong to the user and to nobody else; the profile's .agents
// follows the profile's own permissions, because that is where it lives.
const (
	dirPerm     = 0o755
	privatePerm = 0o700
)

// Isolated are the entries of the real home the sandbox does not mirror,
// because they are exactly where the global configuration leak comes from.
//
// .agents is the convention shared between agents (it is where "npx skills"
// installs with -g) and OpenCode reads it as ~/.agents/**/SKILL.md, whether or
// not it was marked as a target at install time.
var Isolated = []string{".config", ".opencode", ".claude", ".agents"}

// AgentsDir is the name of the skills root shared between agents. Inside the
// sandbox it points at <profile>/.agents, so that installing a skill under the
// shadow HOME writes into the profile, and not into the real home.
const AgentsDir = ".agents"

// The path the sandbox replaces: <shadow>/.config/opencode points at the
// profile. They are constants because Build writes them and LinkTarget reads
// them — callers from outside need not know the layout.
const (
	configDirName = ".config"
	opencodeDir   = "opencode"
)

// Home is a synthetic HOME built for a profile.
type Home struct {
	// Dir is the shadow HOME.
	Dir string
	// ConfigDir is <Dir>/.config.
	ConfigDir string
	// Profile is the profile <Dir>/.config/opencode points at.
	Profile string
	// AgentsDir is <Profile>/.agents, the target of <Dir>/.agents.
	AgentsDir string
}

// Build (re)creates the shadow HOME in dir, mirroring realHome and pointing
// .config/opencode at profileDir. Calling it again is safe and cheap: stale
// links are removed and missing ones are created.
func Build(dir, realHome, profileDir string) (*Home, error) {
	realHome = filepath.Clean(realHome)
	dir = filepath.Clean(dir)
	// The shadow usually lives inside ~/.config/opencode-profiles, that is,
	// inside the real home — that is expected and harmless. Only the degenerate
	// case has to be rejected.
	if dir == realHome {
		return nil, fmt.Errorf("the shadow HOME cannot be the home itself (%s)", dir)
	}
	if err := os.MkdirAll(dir, privatePerm); err != nil {
		return nil, fmt.Errorf("could not create the shadow HOME: %w", err)
	}

	isolated := make(map[string]bool, len(Isolated))
	for _, name := range Isolated {
		isolated[name] = true
	}
	// The shadow must not link its own ancestor back into itself: with the
	// default layout the shadow lives in ~/.config/opencode-profiles/.homes,
	// and mirroring opencode-profiles inside the shadow makes the shadow
	// contain itself — an infinite symlink cycle that recurses forever any
	// watcher or search scanning ~/.config (it took VSCode's renderer down
	// with OOM).
	for name := range ancestorSkip(realHome, dir) {
		isolated[name] = true
	}

	// Level 1: mirror $HOME, minus the isolated entries. .config and .agents go
	// into keep because they are built just below — without that, pruning would
	// remove them on every run, only to recreate them.
	keep := map[string]bool{configDirName: true, AgentsDir: true}
	if err := mirror(realHome, dir, isolated, keep); err != nil {
		return nil, err
	}

	// Level 2: mirror ~/.config, minus opencode (which becomes the profile)
	// and minus the shadow's own ancestor — the note in Level 1 explains why.
	configDir := filepath.Join(dir, configDirName)
	if err := os.MkdirAll(configDir, privatePerm); err != nil {
		return nil, err
	}
	realConfig := filepath.Join(realHome, configDirName)
	skip := map[string]bool{opencodeDir: true}
	for name := range ancestorSkip(realConfig, dir) {
		skip[name] = true
	}
	if err := mirror(realConfig, configDir, skip, nil); err != nil {
		return nil, err
	}

	// And finally the profile in place of the global configuration.
	link := filepath.Join(configDir, opencodeDir)
	if err := replaceSymlink(link, profileDir); err != nil {
		return nil, err
	}

	// The profile's ~/.agents. The real directory lives inside the profile —
	// and not in the shadow HOME — so that clone/import carry it along and so
	// that deleting the shadow still destroys nothing.
	agents := filepath.Join(profileDir, AgentsDir)
	if err := os.MkdirAll(agents, dirPerm); err != nil {
		return nil, fmt.Errorf("could not create %s: %w", agents, err)
	}
	if err := replaceSymlink(filepath.Join(dir, AgentsDir), agents); err != nil {
		return nil, err
	}

	return &Home{Dir: dir, ConfigDir: configDir, Profile: profileDir, AgentsDir: agents}, nil
}

// LinkTarget returns the profile a shadow HOME points at, or "" when it has not
// been built yet — which is normal: the shadow is born on the first launch and
// rebuilt on every one.
//
// It exists so that "ocp doctor" can check whether the shadow points where it
// should without having to know how it is built inside.
func LinkTarget(shadowHome string) string {
	target, err := os.Readlink(filepath.Join(shadowHome, configDirName, opencodeDir))
	if err != nil {
		return ""
	}
	return target
}

// ancestorSkip returns the entry of src that contains the shadow HOME dir
// itself, so mirror does not link the shadow's own ancestor back into it.
// With the default layout that entry is ~/.config/opencode-profiles; linking
// it would make the shadow contain itself, an infinite symlink cycle.
func ancestorSkip(src, dir string) map[string]bool {
	rel, err := filepath.Rel(src, dir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return nil
	}
	return map[string]bool{strings.SplitN(rel, string(filepath.Separator), 2)[0]: true}
}

// mirror makes sure dst holds a symlink for every entry of src that is not in
// skip, and removes the symlinks left over from previous runs. Entries in keep
// are never removed, even when they are not symlinks.
func mirror(src, dst string, skip, keep map[string]bool) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("could not read %s: %w", src, err)
	}

	want := make(map[string]bool, len(entries))
	for _, e := range entries {
		name := e.Name()
		if skip[name] {
			continue
		}
		want[name] = true
		if err := replaceSymlink(filepath.Join(dst, name), filepath.Join(src, name)); err != nil {
			return err
		}
	}

	// Pruning: we only remove symlinks we would have created ourselves, never
	// real files or directories.
	existing, err := os.ReadDir(dst)
	if err != nil {
		return err
	}
	for _, e := range existing {
		name := e.Name()
		if want[name] || keep[name] {
			continue
		}
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		if err := os.Remove(filepath.Join(dst, name)); err != nil {
			return fmt.Errorf("could not remove the stale link %s: %w", name, err)
		}
	}
	return nil
}

// replaceSymlink creates (or recreates) link pointing at target.
func replaceSymlink(link, target string) error {
	if current, err := os.Readlink(link); err == nil && current == target {
		return nil
	}
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("could not replace %s: %w", link, err)
	}
	if err := os.Symlink(target, link); err != nil {
		return fmt.Errorf("could not create the link %s -> %s: %w", link, target, err)
	}
	return nil
}

// Env returns base with the variables adjusted to run inside the sandbox.
// realHome is used to keep data, cache and state in the real directories.
//
// dataHome, when not empty, points XDG_DATA_HOME at a directory of the
// profile's own: that is what separates credentials, sessions and database
// across profiles. Empty (the default) keeps all of it shared with the real
// home.
func (h *Home) Env(base []string, realHome, dataHome string) []string {
	env := base
	env = xdg.Set(env, xdg.Home, h.Dir)
	env = xdg.Set(env, xdg.ConfigHome, h.ConfigDir)

	// Data, cache and state stay shared: that is where auth.json, the sessions
	// and the database live. If the user already sets the XDG roots, we respect
	// them.
	for _, v := range []struct{ key, fallback string }{
		{xdg.DataHome, filepath.Join(realHome, ".local", "share")},
		{xdg.CacheHome, filepath.Join(realHome, ".cache")},
		{xdg.StateHome, filepath.Join(realHome, ".local", "state")},
	} {
		value := xdg.Lookup(base, v.key)
		if value == "" {
			value = v.fallback
		}
		env = xdg.Set(env, v.key, value)
	}

	// Data isolation comes afterwards and beats even an inherited
	// XDG_DATA_HOME — for the same reason as XDG_CONFIG_HOME: inheriting the
	// environment's would send the profile back to the very data it is
	// supposed to be leaving behind.
	if dataHome != "" {
		env = xdg.Set(env, xdg.DataHome, dataHome)
	}
	return env
}
