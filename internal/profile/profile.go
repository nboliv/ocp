// Package profile implements resolution, listing, creation and cloning of the
// OpenCode configuration profiles ocp manages.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nboliv/ocp/internal/xdg"
)

const (
	// EnvProfilesDir is the variable that overrides the profiles root
	// directory.
	EnvProfilesDir = "OCP_PROFILES_DIR"
	// EnvConfigDir is the variable OpenCode itself reads to discover where
	// agent/, skills/, plugin/ and opencode.json live.
	EnvConfigDir = "OPENCODE_CONFIG_DIR"
	// EnvProfile carries the name of the running profile. OpenCode does not
	// read it: it exists so that plugins, statuslines and shell prompts know
	// where they are.
	EnvProfile = "OPENCODE_PROFILE"

	// AgentDir, SkillsDir, CommandDir and PluginDir are the subdirectories
	// created by "ocp new". OpenCode also reads the singular/plural variants of
	// each one — see Kind.Dirs.
	AgentDir   = "agent"
	SkillsDir  = "skills"
	CommandDir = "command"
	PluginDir  = "plugin"

	// ConfigFile is a profile's main configuration file.
	ConfigFile = "opencode.json"
	// SkillFile is the manifest of each skill.
	SkillFile = "SKILL.md"

	currentFile = ".current"
	// homesDir holds the shadow HOMEs used to isolate each profile.
	homesDir = ".homes"
)

// Permissions for the files and directories ocp creates.
//
// privatePerm applies to what belongs to the user and to nobody else: the
// shadow HOME, private V2 service state and isolated data with credentials.
const (
	dirPerm     = 0o755
	privatePerm = 0o700
	filePerm    = 0o644
)

// NotFoundError is returned when a profile does not exist. It carries the list
// of available profiles to serve as a suggestion to the user.
type NotFoundError struct {
	Name      string
	Root      string
	Available []string
}

func (e *NotFoundError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "profile %q not found in %s", e.Name, e.Root)
	if len(e.Available) == 0 {
		b.WriteString("\nno profiles available — create one with: ocp new <profile>")
		return b.String()
	}
	b.WriteString("\navailable profiles:")
	for _, n := range e.Available {
		b.WriteString("\n  " + n)
	}
	return b.String()
}

// ExistsError is returned when trying to create/clone over an existing profile.
type ExistsError struct {
	Name string
	Dir  string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("profile %q already exists in %s", e.Name, e.Dir)
}

// Store represents the root directory holding all the profiles.
type Store struct {
	Root string
}

// DefaultRoot returns the profiles root directory, honouring $OCP_PROFILES_DIR
// and falling back to ~/.config/opencode-profiles.
//
// XDG_CONFIG_HOME deliberately stays out of this: the profiles root belongs to
// ocp, and whoever wants to move it has a variable of their own.
func DefaultRoot() (string, error) {
	return xdg.Base(EnvProfilesDir, ".config", "opencode-profiles")
}

// Open creates a Store pointing at the default root directory.
func Open() (*Store, error) {
	root, err := DefaultRoot()
	if err != nil {
		return nil, err
	}
	return &Store{Root: root}, nil
}

// NewStore creates a Store for a specific root directory (useful in tests).
func NewStore(root string) *Store { return &Store{Root: root} }

// ValidateName makes sure the profile name can become a plain directory inside
// the root, without escaping it.
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("empty profile name")
	}
	if name != strings.TrimSpace(name) {
		return fmt.Errorf("profile name %q cannot have leading or trailing spaces", name)
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("profile name %q cannot start with a dot", name)
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, os.PathSeparator) {
		return fmt.Errorf("profile name %q cannot contain a path separator", name)
	}
	if name != filepath.Base(name) {
		return fmt.Errorf("invalid profile name %q", name)
	}
	return nil
}

// Path returns the absolute path of the profile (which need not exist).
func (s *Store) Path(name string) string {
	return filepath.Join(s.Root, name)
}

// HomePath returns the path of the shadow HOME used to isolate the profile.
func (s *Store) HomePath(name string) string {
	return filepath.Join(s.Root, homesDir, name)
}

// StatePath returns the private service-state root used by V2 profiles.
func (s *Store) StatePath(name string) string {
	return filepath.Join(s.HomePath(name), ".ocp-state")
}

// List returns the names of the existing profiles, in alphabetical order.
// A missing root is not an error: it returns an empty list.
func (s *Store) List() ([]string, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("could not read %s: %w", s.Root, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !e.IsDir() {
			// Follow symlinks to directories.
			info, err := os.Stat(filepath.Join(s.Root, name))
			if err != nil || !info.IsDir() {
				continue
			}
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// Exists reports whether the profile exists as a directory.
func (s *Store) Exists(name string) bool {
	if ValidateName(name) != nil {
		return false
	}
	info, err := os.Stat(s.Path(name))
	return err == nil && info.IsDir()
}

// Resolve returns the absolute path of the profile, or a *NotFoundError
// carrying the available profiles as a suggestion.
func (s *Store) Resolve(name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if s.Exists(name) {
		return s.Path(name), nil
	}
	available, _ := s.List()
	return "", &NotFoundError{Name: name, Root: s.Root, Available: available}
}

const configTemplate = `{
  "$schema": "https://opencode.ai/config.json",
  "default_agent": %s
}
`

const agentTemplate = `---
name: %s
description: Main agent of the %s profile
mode: primary
---

# %s

Describe here how this profile's agent should behave: project context,
conventions, preferred tools, and what it should and should not do.
`

// Create creates the structure of a new profile and returns its path.
func (s *Store) Create(name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	dir := s.Path(name)
	if _, err := os.Stat(dir); err == nil {
		return "", &ExistsError{Name: name, Dir: dir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := ensureKindDirs(dir); err != nil {
		return "", err
	}

	quoted, err := json.Marshal(name)
	if err != nil {
		return "", err
	}
	config := fmt.Sprintf(configTemplate, quoted)
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(config), filePerm); err != nil {
		return "", err
	}

	agent := fmt.Sprintf(agentTemplate, name, name, name)
	agentPath := filepath.Join(dir, AgentDir, name+".md")
	if err := os.WriteFile(agentPath, []byte(agent), filePerm); err != nil {
		return "", err
	}
	return dir, nil
}

// Clone copies the whole src profile into dst, renaming the main agent
// (agent/<src>.md -> agent/<dst>.md), updating the "name:" field of its
// frontmatter and the "default_agent" of opencode.json.
func (s *Store) Clone(src, dst string) (string, error) {
	if err := ValidateName(dst); err != nil {
		return "", err
	}
	srcDir, err := s.Resolve(src)
	if err != nil {
		return "", err
	}
	dstDir := s.Path(dst)
	if _, err := os.Stat(dstDir); err == nil {
		return "", &ExistsError{Name: dst, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := copyDir(srcDir, dstDir); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	if err := renameAgent(dstDir, src, dst); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	if err := setDefaultAgent(dstDir, dst); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	return dstDir, nil
}

// renameAgent renames agent/<src>.md to agent/<dst>.md and adjusts the
// frontmatter. Profiles without that file are silently ignored.
func renameAgent(profileDir, src, dst string) error {
	oldPath := filepath.Join(profileDir, AgentDir, src+".md")
	newPath := filepath.Join(profileDir, AgentDir, dst+".md")

	if _, err := os.Stat(oldPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if oldPath != newPath {
		if err := os.Rename(oldPath, newPath); err != nil {
			return fmt.Errorf("could not rename the agent: %w", err)
		}
	}

	data, err := os.ReadFile(newPath)
	if err != nil {
		return err
	}
	updated, changed := SetFrontmatterField(data, "name", dst)
	if !changed {
		return nil
	}
	info, err := os.Stat(newPath)
	if err != nil {
		return err
	}
	return os.WriteFile(newPath, updated, info.Mode().Perm())
}

// LoadConfig reads a profile's opencode.json. A profile without that file
// returns (nil, nil) — that is a valid state, OpenCode has its defaults.
// Invalid JSON becomes an explicit error, because then the profile will not
// open.
func LoadConfig(profileDir string) (map[string]any, error) {
	configPath := filepath.Join(profileDir, ConfigFile)
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", configPath, err)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	return cfg, nil
}

// setDefaultAgent updates "default_agent" in the profile's opencode.json. A
// missing file is ignored; invalid JSON becomes an explicit error.
func setDefaultAgent(profileDir, agent string) error {
	cfg, err := LoadConfig(profileDir)
	if err != nil || cfg == nil {
		return err
	}
	configPath := filepath.Join(profileDir, ConfigFile)
	cfg["default_agent"] = agent

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')

	info, err := os.Stat(configPath)
	if err != nil {
		return err
	}
	return os.WriteFile(configPath, out, info.Mode().Perm())
}

// Delete removes the whole profile from disk and clears the current-profile
// record in case it pointed at the removed profile.
func (s *Store) Delete(name string) (string, error) {
	dir, err := s.Resolve(name)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("could not remove %s: %w", dir, err)
	}
	// The shadow holds links and private V2 service state; removing it does not
	// touch the real home.
	if err := os.RemoveAll(s.HomePath(name)); err != nil {
		return "", fmt.Errorf("could not remove the shadow HOME: %w", err)
	}
	// The isolated data, on the other hand, is real data — credentials,
	// sessions and a database that exist only here. The caller must have warned
	// first.
	if err := os.RemoveAll(s.DataPath(name)); err != nil {
		return "", fmt.Errorf("could not remove the profile data: %w", err)
	}
	if current, _ := s.Current(); current == name {
		os.Remove(filepath.Join(s.Root, currentFile))
	}
	return dir, nil
}

// Orphans returns the internal directories — shadow HOME and data — left over
// from profiles that no longer exist. They show up when somebody deletes a
// profile outside ocp, with an "rm -rf" on the directory. The data ones are
// what matter: they hold credentials and cannot be regenerated.
func (s *Store) Orphans() ([]string, error) {
	var out []string
	for _, sub := range []string{homesDir, dataDir} {
		dir := filepath.Join(s.Root, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("could not read %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() && !s.Exists(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// importSkip are artefacts OpenCode regenerates by itself and that make no
// sense to copy into a profile (node_modules gets to a few MB).
var importSkip = map[string]bool{
	"node_modules": true,
	".git":         true,
}

// ImportSkip reports whether a top-level artefact is omitted from profile
// copies and exports.
func ImportSkip(name string) bool { return importSkip[name] }

// DefaultConfigDir returns OpenCode's global configuration directory, honouring
// XDG_CONFIG_HOME.
func DefaultConfigDir() (string, error) {
	base, err := xdg.Base(xdg.ConfigHome, ".config")
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "opencode"), nil
}

// Import copies srcDir (by default OpenCode's global configuration) into a new
// profile, skipping regenerable artefacts such as node_modules. It returns the
// path of the created profile and what was skipped.
func (s *Store) Import(name, srcDir string) (string, []string, error) {
	if err := ValidateName(name); err != nil {
		return "", nil, err
	}
	info, err := os.Stat(srcDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil, fmt.Errorf("source configuration not found in %s", srcDir)
		}
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("%s is not a directory", srcDir)
	}

	dstDir := s.Path(name)
	if _, err := os.Stat(dstDir); err == nil {
		return "", nil, &ExistsError{Name: name, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	if sameOrInside(srcDir, dstDir) {
		return "", nil, fmt.Errorf("source %s and destination %s overlap", srcDir, dstDir)
	}

	var skipped []string
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dstDir, dirPerm); err != nil {
		return "", nil, err
	}
	for _, e := range entries {
		if importSkip[e.Name()] {
			skipped = append(skipped, e.Name())
			continue
		}
		src := filepath.Join(srcDir, e.Name())
		dst := filepath.Join(dstDir, e.Name())
		if e.IsDir() {
			err = copyDir(src, dst)
		} else {
			var info fs.FileInfo
			if info, err = e.Info(); err == nil {
				err = copyFile(src, dst, info.Mode().Perm())
			}
		}
		if err != nil {
			os.RemoveAll(dstDir)
			return "", nil, err
		}
	}

	// An imported profile needs the standard directories so that "ocp skills",
	// "ocp plugins" and friends have somewhere to write later.
	if err := ensureKindDirs(dstDir); err != nil {
		os.RemoveAll(dstDir)
		return "", nil, err
	}
	return dstDir, skipped, nil
}

// ensureKindDirs creates the default directory of each kind, but only when none
// of the variants OpenCode reads already exists.
//
// The detail matters on import: the global configuration tends to use the
// plural form (agents/, commands/, plugins/), and creating the singular one
// next to it would leave two directories per kind — one of them always empty —
// in the freshly created profile.
func ensureKindDirs(dir string) error {
	for _, k := range AllKinds {
		if hasKindDir(dir, k) {
			continue
		}
		sub := filepath.Join(dir, k.PrimaryDir())
		if err := os.MkdirAll(sub, dirPerm); err != nil {
			return fmt.Errorf("could not create %s: %w", sub, err)
		}
	}
	return nil
}

// hasKindDir reports whether any of the variants read by OpenCode already
// exists.
func hasKindDir(dir string, k Kind) bool {
	for _, name := range k.Dirs() {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// sameOrInside reports whether a and b are the same path or one contains the
// other.
func sameOrInside(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if a == b {
		return true
	}
	return strings.HasPrefix(b, a+string(filepath.Separator)) ||
		strings.HasPrefix(a, b+string(filepath.Separator))
}

// Current returns the profile used last, or "" when there is no record.
func (s *Store) Current() (string, error) {
	data, err := os.ReadFile(filepath.Join(s.Root, currentFile))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// SetCurrent records the profile used last.
func (s *Store) SetCurrent(name string) error {
	if err := os.MkdirAll(s.Root, dirPerm); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Root, currentFile), []byte(name+"\n"), filePerm)
}

// copyDir recursively copies src into dst, preserving permissions and
// recreating symlinks as symlinks.
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		switch {
		case d.IsDir():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm())
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			// The walk root is a profile directory the user named, so an
			// attacker who can race this link in could already write the
			// profile directly.
			// #nosec G122 -- the walk root is a directory the user named.
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return copyFile(path, target, info.Mode().Perm())
		default:
			// Sockets, pipes and the like make no sense in a profile.
			return nil
		}
	})
}

// copyFile copies src into dst, creating the destination with mode. The
// permission is explicit because not every caller comes from a WalkDir:
// SeedCredentials needs to preserve auth.json's 0600.
func copyFile(src, dst string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), dirPerm); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
