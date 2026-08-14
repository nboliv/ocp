package profile

// Data isolation.
//
// By default every profile shares the real home's XDG_DATA_HOME: the
// credentials (auth.json), the sessions, the history and OpenCode's database
// are the same in any profile. That is almost always what you want — switching
// profiles changes the agents, the skills and the plugins, not the account nor
// what has already been discussed.
//
// A profile marked with the .ocp-data file gets an XDG_DATA_HOME of its own in
// <root>/.data/<profile>, and with it a separate account, sessions and
// database. That is what lets you keep two different accounts on the same
// machine. The cost is real, and that is why isolation is opt-in: the history
// stops being shared, OpenCode downloads again whatever it keeps in
// <XDG_DATA_HOME>/opencode/bin and the profile's database grows on its own.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nboliv/ocp/internal/xdg"
)

const (
	// DataMarker is the file, inside the profile, that turns data isolation on.
	// The name starts with a dot because the profile is read by OpenCode as if
	// it were ~/.config/opencode, and ocp's listings ignore hidden entries.
	DataMarker = ".ocp-data"

	// dataDir holds the XDG_DATA_HOME of the profiles with isolated data.
	dataDir = ".data"

	// dataSubdir is the directory OpenCode creates inside XDG_DATA_HOME.
	dataSubdir = "opencode"
)

// markerTemplate is the content of .ocp-data. Nobody reads it: it exists only
// to explain the file to whoever finds it in the profile.
const markerTemplate = `Profile with isolated data.

This profile's credentials, sessions, history and database live in:
  %s

This file is what turns isolation on. Delete it to go back to sharing the data
with the real home — the directory above stays where it is.
`

// CredentialFiles are OpenCode's credential files inside
// <XDG_DATA_HOME>/opencode. They are the only ones ocp copies when isolating a
// profile's data: the database and the sessions are deliberately left out,
// because what you want to inherit is the login, not the history (opencode.db
// easily goes past 70 MB).
var CredentialFiles = []string{"auth.json", "account.json"}

// DataPath returns the XDG_DATA_HOME of a profile with isolated data. The path
// exists even if the profile shares its data — in which case nobody uses it.
func (s *Store) DataPath(name string) string {
	return filepath.Join(s.Root, dataDir, name)
}

// dataMark turns data isolation on. It is the only marker with an "after": the
// directory has to exist before the launch, because it is OpenCode that writes
// into it.
var dataMark = marker{
	file:    DataMarker,
	on:      "turn data isolation on",
	off:     "turn data isolation off",
	explain: func(s *Store, name string) string { return fmt.Sprintf(markerTemplate, s.DataPath(name)) },
	after:   func(s *Store, name string) error { _, err := s.EnsureDataDir(name); return err },
}

// DataIsolated reports whether the profile has data of its own instead of
// sharing it with the real home.
func (s *Store) DataIsolated(name string) bool { return s.hasMarker(name, dataMark) }

// SetDataIsolated turns a profile's data isolation on or off.
//
// Turning it off does not delete <root>/.data/<profile>: the data stays there,
// intact, ready for when isolation is turned back on. Whoever wants it really
// gone uses "ocp rm".
func (s *Store) SetDataIsolated(name string, on bool) error {
	return s.toggleMarker(name, dataMark, on)
}

// DefaultDataHome returns the data root OpenCode uses by default, honouring
// $XDG_DATA_HOME and falling back to ~/.local/share. It is the root, not the
// OpenCode directory inside it.
func DefaultDataHome() (string, error) {
	return xdg.Base(xdg.DataHome, ".local", "share")
}

// EnsureDataDir creates, if needed, and returns the profile's XDG_DATA_HOME.
//
// The directory has to exist before the launch: OpenCode writes into it.
// Marking the profile and opening it are different paths that reach here, and
// both have to create it with the same permissions — this is where the
// credentials live.
func (s *Store) EnsureDataDir(name string) (string, error) {
	dir := s.DataPath(name)
	if err := os.MkdirAll(dir, privatePerm); err != nil {
		return "", fmt.Errorf("could not create the data directory: %w", err)
	}
	return dir, nil
}

// CredentialsPresent returns, in order, the CredentialFiles that exist inside
// dataHome (an XDG_DATA_HOME root).
func CredentialsPresent(dataHome string) []string {
	var found []string
	for _, name := range CredentialFiles {
		if _, err := os.Stat(filepath.Join(dataHome, dataSubdir, name)); err == nil {
			found = append(found, name)
		}
	}
	return found
}

// SeedCredentials copies the credentials from srcHome to dstHome — both
// XDG_DATA_HOME roots, that is, the files live in <root>/opencode/. It returns
// the copied names.
//
// Files missing at the source are skipped and existing destinations are not
// overwritten: seeding credentials is a convenience so a new profile is born
// authenticated, never a way to overwrite a profile's login.
func SeedCredentials(dstHome, srcHome string) ([]string, error) {
	if sameOrInside(srcHome, dstHome) {
		return nil, nil
	}
	var copied []string
	for _, name := range CredentialFiles {
		src := filepath.Join(srcHome, dataSubdir, name)
		info, err := os.Stat(src)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return copied, err
		}
		dst := filepath.Join(dstHome, dataSubdir, name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), privatePerm); err != nil {
			return copied, err
		}
		// The permission comes from the source: OpenCode's auth.json is 0600
		// and has to stay that way.
		if err := copyFile(src, dst, info.Mode().Perm()); err != nil {
			return copied, fmt.Errorf("could not copy %s: %w", name, err)
		}
		copied = append(copied, name)
	}
	return copied, nil
}
