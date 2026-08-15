package profile

// Profile markers.
//
// Every per-profile option — strict mode, data isolation, a binary of its own —
// is switched on by a file inside the profile itself. The name starts with a
// dot because the profile is read by OpenCode as if it were
// ~/.config/opencode: anything visible in there would become configuration for
// it. ocp's own listings also ignore hidden entries, so the marker does not
// pollute "ocp skills" and friends.
//
// Keeping the option inside the profile — and not in an index at the root — is
// what makes "ocp clone" and "ocp import" inherit it for free, "ocp mv" carry
// it along and "ocp rm" delete it with the rest.
//
// This file is only the mechanism. Each option is declared where it is
// explained: strict mode and the binary in options.go, data isolation in
// data.go.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// marker describes a marker file inside the profile.
type marker struct {
	// file is the file name, always starting with a dot.
	file string
	// on and off complete "could not ..." when switching the option on or off
	// fails. Different markers talk about different things: one is switched on
	// and off, another is pinned and unpinned.
	on, off string
	// explain returns the text written when the option is switched on. Nobody
	// reads it: it exists to explain the file to whoever finds it in the
	// profile. Markers that hold a value (rather than a state) leave this nil.
	explain func(s *Store, name string) string
	// after runs after switching on, for what the file does not settle on its
	// own.
	after func(s *Store, name string) error
}

// hasMarker reports whether the marker is present in the profile. An invalid
// name never has a marker — asking is not an operation that should fail.
func (s *Store) hasMarker(name string, m marker) bool {
	if ValidateName(name) != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(s.Path(name), m.file))
	return err == nil
}

// readMarker returns the first line of the marker, trimmed, or "" when it does
// not exist or cannot be read.
//
// Only the first line: that way you can leave a comment below the value. An
// unreadable marker does not become an error — falling back to the default
// beats keeping the profile from opening because of an auxiliary file.
func (s *Store) readMarker(name string, m marker) string {
	if ValidateName(name) != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(s.Path(name), m.file))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line)
}

// putMarker writes the marker with content. The profile must exist.
func (s *Store) putMarker(name string, m marker, content string) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, m.file), []byte(content), filePerm); err != nil {
		return fmt.Errorf("could not %s: %w", m.on, err)
	}
	if m.after != nil {
		return m.after(s, name)
	}
	return nil
}

// dropMarker removes the marker. Its absence is not an error: switching off
// what is already off is the intended result.
func (s *Store) dropMarker(name string, m marker) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, m.file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("could not %s: %w", m.off, err)
	}
	return nil
}

// toggleMarker switches a state option on or off, writing the marker's
// explanation when switching on.
func (s *Store) toggleMarker(name string, m marker, on bool) error {
	if !on {
		return s.dropMarker(name, m)
	}
	content := ""
	if m.explain != nil {
		content = m.explain(s, name)
	}
	return s.putMarker(name, m, content)
}
