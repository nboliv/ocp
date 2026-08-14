package launch

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHome monta um home de teste com uma pasta que o OpenCode acharia subindo
// a partir do cwd.
//
// Ele não mexe no $HOME nem no diretório do processo: o WarnCwdLeak recebe os
// dois como argumento, então descrever o ambiente basta — e os testes podem
// rodar em paralelo sem disputar estado global.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	// No macOS o TempDir vem por /var, que é link para /private/var; o CheckCwd
	// compara strings, então os dois caminhos têm que vir da mesma fonte.
	return home
}

func TestWarnCwdLeakAvisaDentroDoHome(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, false)

	got := buf.String()
	if !strings.Contains(got, "~/.claude") || !strings.Contains(got, "isolamento") {
		t.Errorf("aviso = %q", got)
	}
}

func TestWarnCwdLeakCalaNoModoCompartilhado(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, true, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: --shared não promete isolamento", buf.String())
	}
}

func TestWarnCwdLeakCalaNoModoEstrito(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, true)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: o modo estrito fecha essa brecha", buf.String())
	}
}

func TestWarnCwdLeakRespeitaOptOut(t *testing.T) {
	home := fakeHome(t)
	t.Setenv(EnvNoCwdWarning, "1")

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio com %s definida", buf.String(), EnvNoCwdWarning)
	}
}

func TestWarnCwdLeakCalaDentroDeRepo(t *testing.T) {
	home := fakeHome(t)
	repo := filepath.Join(home, "projeto")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	WarnCwdLeak(&buf, repo, home, false, false)

	if buf.Len() != 0 {
		t.Errorf("aviso = %q, quer silêncio: o repo interrompe a busca", buf.String())
	}
}

func TestWarnCwdLeakCalaSemAmbiente(t *testing.T) {
	home := fakeHome(t)

	// Sem saber onde está, o aviso não tem o que dizer — e nunca pode impedir
	// o launch por isso.
	for _, tc := range []struct{ cwd, home string }{
		{"", home},
		{home, ""},
		{"", ""},
	} {
		var buf bytes.Buffer
		WarnCwdLeak(&buf, tc.cwd, tc.home, false, false)
		if buf.Len() != 0 {
			t.Errorf("WarnCwdLeak(%q, %q) = %q, quer silêncio", tc.cwd, tc.home, buf.String())
		}
	}
}
