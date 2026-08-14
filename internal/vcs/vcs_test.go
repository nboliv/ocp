package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsRepoRoot(t *testing.T) {
	base := t.TempDir()

	// Ordinary repository: .git is a directory.
	ordinary := filepath.Join(base, "ordinary")
	if err := os.MkdirAll(filepath.Join(ordinary, Marker), 0o755); err != nil {
		t.Fatal(err)
	}
	// Worktree or submodule: .git is a file pointing at the real repository.
	worktree := filepath.Join(base, "worktree")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, Marker),
		[]byte("gitdir: /somewhere/else\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A plain directory, with no repository.
	loose := filepath.Join(base, "loose")
	if err := os.MkdirAll(loose, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		dir  string
		want bool
	}{
		{ordinary, true},
		{worktree, true},
		{loose, false},
		{filepath.Join(base, "does-not-exist"), false},
	} {
		if got := IsRepoRoot(tc.dir); got != tc.want {
			t.Errorf("IsRepoRoot(%s) = %v, want %v", filepath.Base(tc.dir), got, tc.want)
		}
	}
}
