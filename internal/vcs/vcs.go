// Package vcs answers the only question ocp asks version control: where the
// repository starts.
//
// It comes up in two places that must agree: the search for the project binding
// (.ocp, in package profile) and the search for project configuration that
// opencode performs walking up from the working directory (in package sandbox).
// Both stop at the same ceiling, and it is that coincidence that makes the leak
// warning apply exactly where the binding applies.
package vcs

import (
	"os"
	"path/filepath"
)

// Marker is what marks the root of a git repository.
const Marker = ".git"

// IsRepoRoot reports whether dir contains a .git. It may be a directory (an
// ordinary repository) or a file (a worktree or submodule), so the check is for
// existence rather than type.
func IsRepoRoot(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, Marker))
	return err == nil
}
