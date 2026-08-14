package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/sandbox"
)

func TestExecRodaComOHomeSombra(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("exec", "backend", "--", "echo", "oi")

	if !h.launcher.called {
		t.Fatal("o comando não foi executado")
	}
	if !strings.HasSuffix(h.launcher.bin, "echo") {
		t.Errorf("bin = %q, quer o echo resolvido no PATH", h.launcher.bin)
	}
	if strings.Join(h.launcher.args, " ") != "oi" {
		t.Errorf("args = %v, quer apenas os argumentos do comando", h.launcher.args)
	}

	// O ambiente é o mesmo do launch isolado.
	wantHome := h.store.HomePath("backend")
	if got := h.launcher.envValue("HOME"); got != wantHome {
		t.Errorf("HOME = %q, quer %q", got, wantHome)
	}
	if got := h.launcher.envValue("OPENCODE_CONFIG_DIR"); got != "" {
		t.Errorf("OPENCODE_CONFIG_DIR = %q, quer vazio no modo isolado", got)
	}
}

// O ponto do exec: ~/.agents dentro do sandbox é o do perfil, então um
// "npx skills add -g" escreve no perfil.
func TestExecApontaAgentsParaOPerfil(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("exec", "backend", "--", "echo", "oi")

	link := filepath.Join(h.store.HomePath("backend"), sandbox.AgentsDir)
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("link .agents: %v", err)
	}
	if want := filepath.Join(h.store.Path("backend"), sandbox.AgentsDir); target != want {
		t.Errorf(".agents -> %q, quer %q", target, want)
	}
}

// O "--" é opcional, e as flags do comando não podem ser interpretadas pelo ocp.
func TestExecRepassaFlagsDoComando(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("exec", "backend", "echo", "-g", "--force")

	if strings.Join(h.launcher.args, " ") != "-g --force" {
		t.Errorf("args = %v, quer as flags repassadas intactas", h.launcher.args)
	}
}

func TestExecErros(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	casos := []struct {
		nome string
		args []string
		quer string
	}{
		{"sem argumentos", []string{"exec"}, "informe o perfil"},
		{"sem comando", []string{"exec", "backend"}, "informe o comando"},
		{"só o separador", []string{"exec", "backend", "--"}, "informe o comando"},
		{"perfil inexistente", []string{"exec", "fantasma", "echo"}, "não encontrado"},
		{"comando inexistente", []string{"exec", "backend", "nao-existe-mesmo-123"}, "não encontrado no PATH"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			out, err := h.run(c.args...)
			if err == nil {
				t.Fatalf("esperava erro, saída = %q", out)
			}
			if !strings.Contains(err.Error(), c.quer) {
				t.Errorf("erro = %v, quer conter %q", err, c.quer)
			}
			if h.launcher.called {
				t.Error("nada deveria ter sido executado")
			}
		})
	}
}
