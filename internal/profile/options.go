package profile

// Per-profile options: strict mode and a binary of its own. The marker-file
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
)

// strictText returns the contents of .ocp-strict. Nobody reads it: it exists to
// explain the file to whoever finds it in the profile.
//
// The list of variables is generated from StrictEnv rather than written by
// hand, so that the explanation cannot drift from what the launch actually
// sets.
func strictText() string {
	var b strings.Builder
	b.WriteString("Profile in strict mode.\n\nocp opens this profile with:\n")
	for _, v := range StrictEnv {
		fmt.Fprintf(&b, "  %-34s   %s\n", v.Key+"="+v.Value, v.Note)
	}
	b.WriteString(`
With that, the profile sees only its own configuration, even when opencode is
opened from a directory that reaches the real home. The cost is that the skills
installed under <profile>/.agents (via "npx skills") stop loading too, and
project configuration no longer applies.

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

// StrictEnv are the variables strict mode adds to the launch.
//
// Measured on opencode 1.18.10, opening from a directory inside the home with
// no git repository above it (the worst case): 37 skills loaded without them, 2
// with them — the built-in one and the profile's own.
var StrictEnv = []StrictVar{
	{"OPENCODE_DISABLE_EXTERNAL_SKILLS", "1", "ignores .claude/skills and .agents/skills"},
	{"OPENCODE_DISABLE_PROJECT_CONFIG", "1", "ignores the project's .opencode/"},
}

// AgentsSkillsDir is where "npx skills -g" installs inside a profile, because
// the shadow HOME points ~/.agents there.
var AgentsSkillsDir = filepath.Join(".agents", "skills")

// ListAgentSkills returns the names of the skills installed in
// <profile>/.agents/skills. They do not show up in "ocp skills" — they are
// managed by the CLI that installed them — but strict mode turns them off along
// with the external ones, and so they have to be countable.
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
