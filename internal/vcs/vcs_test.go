package vcs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsRepoRoot(t *testing.T) {
	base := t.TempDir()

	// Repositório comum: .git é diretório.
	comum := filepath.Join(base, "comum")
	if err := os.MkdirAll(filepath.Join(comum, Marker), 0o755); err != nil {
		t.Fatal(err)
	}
	// Worktree ou submódulo: .git é arquivo apontando para o repositório real.
	worktree := filepath.Join(base, "worktree")
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, Marker),
		[]byte("gitdir: /outro/lugar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Diretório qualquer, sem repositório.
	solto := filepath.Join(base, "solto")
	if err := os.MkdirAll(solto, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		dir  string
		want bool
	}{
		{comum, true},
		{worktree, true},
		{solto, false},
		{filepath.Join(base, "nao-existe"), false},
	} {
		if got := IsRepoRoot(tc.dir); got != tc.want {
			t.Errorf("IsRepoRoot(%s) = %v, quer %v", filepath.Base(tc.dir), got, tc.want)
		}
	}
}
