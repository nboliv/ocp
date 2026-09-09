package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindBindingWalksUpUntilFound(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, BindFile), "backend\n")
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	b, err := FindBinding(sub)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || b.Name != "backend" {
		t.Fatalf("binding = %+v, want backend", b)
	}
}

func TestFindBindingStopsAtTheRepoRoot(t *testing.T) {
	root := t.TempDir()
	// The .ocp is above the repository: it belongs to another context.
	writeFile(t, filepath.Join(root, BindFile), "outsider\n")
	repo := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	b, err := FindBinding(repo)
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Errorf("binding = %+v, want nil: the search stops at the repository", b)
	}
}

func TestFindBindingFindsItAtTheRepoRoot(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "project")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, BindFile), "backend\n")
	sub := filepath.Join(repo, "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	b, err := FindBinding(sub)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || b.Name != "backend" {
		t.Fatalf("binding = %+v, want backend starting from the subdirectory", b)
	}
}

func TestFindBindingIgnoresComments(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, BindFile), "# a comment\n\nfrontend\n")

	b, err := FindBinding(root)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || b.Name != "frontend" {
		t.Fatalf("binding = %+v, want frontend", b)
	}
}

func TestFindBindingRejectsInvalidName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, BindFile), "../escape\n")

	if _, err := FindBinding(root); err == nil {
		t.Error("want an error: a name with a separator would escape the profiles root")
	}
}

func TestFindBindingWithoutBinding(t *testing.T) {
	b, err := FindBinding(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Errorf("binding = %+v, want nil", b)
	}
}

func TestWriteAndRemoveBinding(t *testing.T) {
	dir := t.TempDir()

	path, err := WriteBinding(dir, "backend")
	if err != nil {
		t.Fatal(err)
	}
	b, err := FindBinding(dir)
	if err != nil || b == nil || b.Name != "backend" {
		t.Fatalf("after writing: binding = %+v, err = %v", b, err)
	}
	if b.Path != path {
		t.Errorf("path = %q, want %q", b.Path, path)
	}

	removed, err := RemoveBinding(dir)
	if err != nil {
		t.Fatal(err)
	}
	if removed != path {
		t.Errorf("removed = %q, want %q", removed, path)
	}
	// Removing again is not an error, it just returns no path.
	again, err := RemoveBinding(dir)
	if err != nil || again != "" {
		t.Errorf("second removal = (%q, %v), want (\"\", nil)", again, err)
	}
}

func TestFixBindingsLimitsAndPreservesOtherBindings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "one", BindFile), "backend\n")
	writeFile(t, filepath.Join(root, "other", BindFile), "frontend\n")
	writeFile(t, filepath.Join(root, ".hidden", BindFile), "backend\n")
	writeFile(t, filepath.Join(root, "node_modules", BindFile), "backend\n")
	deep := filepath.Join(root, "a", "b", "c", "d", "e", "f", "g")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(deep, BindFile), "backend\n")

	fixed, err := FixBindings([]string{root}, "backend", "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(fixed) != 1 {
		t.Fatalf("fixed = %v, want one binding", fixed)
	}
	if got := readFile(t, filepath.Join(root, "one", BindFile)); got != "api\n" {
		t.Errorf("binding = %q", got)
	}
	if got := readFile(t, filepath.Join(root, "other", BindFile)); got != "frontend\n" {
		t.Errorf("other binding = %q", got)
	}
}
