package cmdutil

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chdirHome aponta o $HOME para um diretório de teste com uma pasta que o
// OpenCode acha subindo a partir do cwd, e entra nele.
func chdirHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)

	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(home); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	// No macOS o TempDir vem por /var, que é link para /private/var; o cwd
	// resolvido é o caminho real, e o CheckCwd compara strings.
	real, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", real)
	return real
}

func TestWarnCwdLeakAvisaDentroDoHome(t *testing.T) {
	chdirHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, false, false)

	got := buf.String()
	if !strings.Contains(got, "~/.claude") || !strings.Contains(got, "isolamento") {
		t.Errorf("aviso = %q", got)
	}
}

func TestWarnCwdLeakCalaNoModoCompartilhado(t *testing.T) {
	chdirHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, true, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: --shared não promete isolamento", buf.String())
	}
}

func TestWarnCwdLeakCalaNoModoEstrito(t *testing.T) {
	chdirHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, false, true)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: o modo estrito fecha essa brecha", buf.String())
	}
}

func TestWarnCwdLeakRespeitaOptOut(t *testing.T) {
	chdirHome(t)
	t.Setenv(EnvNoCwdWarning, "1")

	var buf bytes.Buffer
	WarnCwdLeak(&buf, false, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio com %s definida", buf.String(), EnvNoCwdWarning)
	}
}

func TestWarnCwdLeakCalaDentroDeRepo(t *testing.T) {
	home := chdirHome(t)
	repo := filepath.Join(home, "projeto")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	WarnCwdLeak(&buf, false, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: o repo interrompe a busca", buf.String())
	}
}
