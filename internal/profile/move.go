package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Move renames a profile, carrying along everything indexed by its name.
//
// Renaming is more than moving the directory: the main agent, the
// "default_agent" in opencode.json, the isolated data and the current-profile
// record are all derived from the name. Without this, "ocp clone x y && ocp rm
// x" would be the only way to rename — and it duplicates the isolated data on
// the way, which is exactly what must not be duplicated.
//
// The shadow HOME is not moved but discarded: it holds symlinks and disposable
// V2 service state, all rebuilt on the next launch without touching the real HOME.
func (s *Store) Move(src, dst string) (string, error) {
	if err := ValidateName(dst); err != nil {
		return "", err
	}
	srcDir, err := s.Resolve(src)
	if err != nil {
		return "", err
	}
	if src == dst {
		// Renaming to the same name is not an error, it simply does nothing.
		return srcDir, nil
	}

	dstDir := s.Path(dst)
	if _, err := os.Stat(dstDir); err == nil {
		return "", &ExistsError{Name: dst, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := os.Rename(srcDir, dstDir); err != nil {
		return "", fmt.Errorf("could not rename the profile: %w", err)
	}
	// From here on the profile is already in its new place: any failure undoes
	// the rename so as not to leave the profile half-moved.
	undo := func(cause error) (string, error) {
		os.Rename(dstDir, srcDir)
		return "", cause
	}

	// The isolated data is real and irreplaceable — it has to follow the name,
	// or else the renamed profile opens logged out and the old directory
	// becomes an orphan with credentials inside.
	srcData, dstData := s.DataPath(src), s.DataPath(dst)
	if _, err := os.Stat(srcData); err == nil {
		if err := os.Rename(srcData, dstData); err != nil {
			return undo(fmt.Errorf("could not move the profile data: %w", err))
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return undo(err)
	}

	if err := renameAgent(dstDir, src, dst); err != nil {
		return undo(err)
	}
	if err := setDefaultAgent(dstDir, dst); err != nil {
		return undo(err)
	}
	// The data marker mentions the old path in its text; rewriting it keeps the
	// explanation true.
	if s.DataIsolated(dst) {
		if err := s.SetDataIsolated(dst, true); err != nil {
			return undo(err)
		}
	}

	// Only symlinks: deleting touches nothing real.
	if err := os.RemoveAll(s.HomePath(src)); err != nil {
		return "", fmt.Errorf("could not remove the old shadow HOME: %w", err)
	}
	if current, _ := s.Current(); current == src {
		if err := s.SetCurrent(dst); err != nil {
			return "", err
		}
	}
	return dstDir, nil
}
