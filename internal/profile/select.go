package profile

// Which profile a bare "ocp" would open.
//
// The order exists so that where you work counts for more than the clock: a
// project with a binding always opens the same profile, regardless of which one
// was used last in another tab.
//
//  1. the project's .ocp (walking up from the cwd to the repository root)
//  2. the OCP_PROFILE variable
//  3. the profile used last, which is the interactive menu's default
//
// The question is asked in two places — by the launch, to open, and by the
// doctor, to diagnose what would happen here. They need the same answer, so the
// precedence lives here and not in either of them.

import (
	"os"
	"strings"
)

// Source says what decided the profile.
type Source int

const (
	// SourceNone: nothing decided. There is no binding, no variable and no
	// previous profile — only asking the user is left.
	SourceNone Source = iota
	// SourceBinding: a project's .ocp.
	SourceBinding
	// SourceEnv: the OCP_PROFILE variable.
	SourceEnv
	// SourceCurrent: the profile used last. It is a weaker answer than the
	// other two — it does not open the profile by itself, it is merely what the
	// interactive menu offers as a default.
	SourceCurrent
)

// Selection is the profile the precedence picked, and why.
type Selection struct {
	Name   string
	Source Source
	// Path is the .ocp that declared the binding, when Source is
	// SourceBinding.
	Path string
}

// Origin names what pointed at the profile, for error messages: the binding
// file or the environment variable.
func (s Selection) Origin() string {
	switch s.Source {
	case SourceBinding:
		return s.Path
	case SourceEnv:
		return EnvSelect
	}
	return ""
}

// Select applies the precedence starting from cwd, never interacting and never
// validating that the profile exists — the caller decides what to do with a
// broken binding, and only the launch may ask the user.
//
// An empty cwd skips the binding search, for the case where there is no
// readable working directory.
func (s *Store) Select(cwd string) (Selection, error) {
	if cwd != "" {
		binding, err := FindBinding(cwd)
		if err != nil {
			return Selection{}, err
		}
		if binding != nil {
			return Selection{Name: binding.Name, Source: SourceBinding, Path: binding.Path}, nil
		}
	}
	if name := strings.TrimSpace(os.Getenv(EnvSelect)); name != "" {
		return Selection{Name: name, Source: SourceEnv}, nil
	}
	current, err := s.Current()
	if err != nil {
		return Selection{}, err
	}
	if current == "" {
		return Selection{}, nil
	}
	return Selection{Name: current, Source: SourceCurrent}, nil
}
