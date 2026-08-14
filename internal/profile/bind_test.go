package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindBindingSobeAteAchar(t *testing.T) {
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
		t.Fatalf("binding = %+v, quer backend", b)
	}
}

func TestFindBindingParaNaRaizDoRepo(t *testing.T) {
	root := t.TempDir()
	// O .ocp está acima do repositório: pertence a outro contexto.
	writeFile(t, filepath.Join(root, BindFile), "de-fora\n")
	repo := filepath.Join(root, "projeto")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	b, err := FindBinding(repo)
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Errorf("binding = %+v, quer nil: a busca para no repositório", b)
	}
}

func TestFindBindingAchaNaRaizDoRepo(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "projeto")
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
		t.Fatalf("binding = %+v, quer backend a partir do subdiretório", b)
	}
}

func TestFindBindingIgnoraComentarios(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, BindFile), "# um comentário\n\nfrontend\n")

	b, err := FindBinding(root)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || b.Name != "frontend" {
		t.Fatalf("binding = %+v, quer frontend", b)
	}
}

func TestFindBindingRejeitaNomeInvalido(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, BindFile), "../fuga\n")

	if _, err := FindBinding(root); err == nil {
		t.Error("quer erro: um nome com separador escaparia da raiz dos perfis")
	}
}

func TestFindBindingSemVinculo(t *testing.T) {
	b, err := FindBinding(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b != nil {
		t.Errorf("binding = %+v, quer nil", b)
	}
}

func TestWriteERemoveBinding(t *testing.T) {
	dir := t.TempDir()

	path, err := WriteBinding(dir, "backend")
	if err != nil {
		t.Fatal(err)
	}
	b, err := FindBinding(dir)
	if err != nil || b == nil || b.Name != "backend" {
		t.Fatalf("depois de gravar: binding = %+v, err = %v", b, err)
	}
	if b.Path != path {
		t.Errorf("path = %q, quer %q", b.Path, path)
	}

	removed, err := RemoveBinding(dir)
	if err != nil {
		t.Fatal(err)
	}
	if removed != path {
		t.Errorf("removido = %q, quer %q", removed, path)
	}
	// Remover de novo não é erro, só não devolve caminho.
	again, err := RemoveBinding(dir)
	if err != nil || again != "" {
		t.Errorf("segunda remoção = (%q, %v), quer (\"\", nil)", again, err)
	}
}
