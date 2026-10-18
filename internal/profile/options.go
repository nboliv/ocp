package profile

// Per-profile options: strict mode, a binary and engine of their own. The marker-file
// mechanism lives in marker.go; here is what each option means and what it
// costs.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// StrictMarker is the file that turns a profile's strict mode on.
	StrictMarker = ".ocp-strict"

	// BinMarker holds the path of an opencode binary belonging to this profile
	// alone.
	BinMarker = ".ocp-bin"
	// EngineMarker selects the OpenCode release line for this profile.
	EngineMarker = ".ocp-engine"

	EngineV1 = "v1"
	EngineV2 = "v2"
)

// strictMark turns strict mode on; binMark holds the profile's binary. One is a
// state, the other a value — hence one having an explanation and the other not.
var (
	strictMark = marker{
		file:    StrictMarker,
		on:      "turn strict mode on",
		off:     "turn strict mode off",
		explain: func(*Store, string) string { return strictText() },
	}

	binMark = marker{
		file: BinMarker,
		on:   "pin the profile binary",
		off:  "unpin the profile binary",
	}
	engineMark = marker{
		file: EngineMarker,
		on:   "set the profile engine",
		off:  "reset the profile engine",
	}
)

// strictText returns the contents of .ocp-strict. Nobody reads it: it exists to
// explain the file to whoever finds it in the profile.
//
// The engine-specific variables are generated from StrictEnvFor rather than written by
// hand, so that the explanation cannot drift from what the launch actually
// sets.
func strictText() string {
	var b strings.Builder
	b.WriteString("Profile in strict mode.\n\nocp opens this profile with:\n")
	for _, engine := range []string{EngineV1, EngineV2} {
		fmt.Fprintf(&b, "  %s:\n", engine)
		for _, v := range StrictEnvFor(engine) {
			fmt.Fprintf(&b, "    %-32s   %s\n", v.Key+"="+v.Value, v.Note)
		}
	}
	b.WriteString(`
V1 also disables the profile's .agents skills in strict mode. V2 only sets the
documented project-config suppression variable; external skill suppression is
not documented for that engine.

This file is what turns the mode on. Delete it to go back to the default.
`)
	return b.String()
}

// Strict reports whether the profile runs in strict mode.
func (s *Store) Strict(name string) bool { return s.hasMarker(name, strictMark) }

// SetStrict turns a profile's strict mode on or off.
func (s *Store) SetStrict(name string, on bool) error {
	return s.toggleMarker(name, strictMark, on)
}

// StrictVar is a variable strict mode adds to the launch. Note says what it
// turns off, and is what the profile marker shows to whoever opens it.
type StrictVar struct {
	Key   string
	Value string
	Note  string
}

// StrictEnv are the V1 variables strict mode adds to the launch.
//
// Measured on opencode 1.18.10, opening from a directory inside the home with
// no git repository above it (the worst case): 37 skills loaded without them, 2
// with them — the built-in one and the profile's own.
var StrictEnv = []StrictVar{
	{"OPENCODE_DISABLE_EXTERNAL_SKILLS", "1", "ignores .claude/skills and .agents/skills"},
	{"OPENCODE_DISABLE_PROJECT_CONFIG", "1", "ignores the project's .opencode/"},
}

// StrictEnvFor returns strict-mode variables supported by the selected engine.
// V2 documents project-config suppression but not the V1 external-skills flag;
// global compatibility skill roots are absent from the default shadow HOME.
func StrictEnvFor(engine string) []StrictVar {
	if engine == EngineV2 {
		return []StrictVar{{"OPENCODE_DISABLE_PROJECT_CONFIG", "1", "ignores project configuration"}}
	}
	return StrictEnv
}

// AgentsSkillsDir is where "npx skills -g" installs inside a profile, because
// the shadow HOME points ~/.agents there.
var AgentsSkillsDir = filepath.Join(".agents", "skills")

// ListAgentSkills returns the names of the skills installed in
// <profile>/.agents/skills. They do not show up in "ocp skills" — they are
// managed by the CLI that installed them — but strict mode turns them off in
// V1, and so they have to be countable there.
func ListAgentSkills(profileDir string) ([]string, error) {
	dir := filepath.Join(profileDir, AgentsSkillsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("could not read %s: %w", dir, err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), SkillFile)); err != nil {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

// Bin returns the opencode binary configured for this profile alone, or "" when
// the profile defines none.
func (s *Store) Bin(name string) string { return s.readMarker(name, binMark) }

// SetBin pins (or, with an empty bin, unpins) a profile's opencode binary.
func (s *Store) SetBin(name, bin string) error {
	if bin = strings.TrimSpace(bin); bin == "" {
		return s.dropMarker(name, binMark)
	}
	return s.putMarker(name, binMark, bin+"\n")
}

// Engine returns the profile's pinned engine, defaulting to V1 for absent,
// unreadable or invalid markers. It does not look at the binary: use
// EnginePinned to tell "pinned to V1" from "no marker, follow the binary" —
// launch.Engine is what resolves the engine that actually runs.
func (s *Store) Engine(name string) string {
	if s.readMarker(name, engineMark) == EngineV2 {
		return EngineV2
	}
	return EngineV1
}

// EnginePinned reports whether the profile carries an explicit .ocp-engine
// marker. Without one the engine follows the binary that will run, so a V2
// binary is not silently treated as V1.
func (s *Store) EnginePinned(name string) bool { return s.hasMarker(name, engineMark) }

// ValidEngine reports whether engine is a supported OpenCode release line.
func ValidEngine(engine string) bool { return engine == EngineV1 || engine == EngineV2 }

// SetEngine pins the profile's engine. Both values are written: an explicit V1
// pin has to survive a V2 binary, so "absent marker" is free to mean "follow
// the binary".
func (s *Store) SetEngine(name, engine string) error {
	if !ValidEngine(engine) {
		return fmt.Errorf("invalid engine %q (use %s or %s)", engine, EngineV1, EngineV2)
	}
	return s.putMarker(name, engineMark, engine+"\n")
}
