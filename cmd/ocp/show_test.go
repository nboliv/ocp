package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

func TestShowPerfilCompartilhado(t *testing.T) {
	real := fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend")

	out := h.mustRun("show", "backend")

	for _, want := range []string{
		"backend",
		h.store.Path("backend"),
		"compartilhados com o home real",
		real,
		"agente padrão",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show = %q, faltou %q", out, want)
		}
	}
	// As contagens de cada tipo aparecem.
	for _, label := range []string{"agentes", "skills", "comandos", "plugins"} {
		if !strings.Contains(out, label) {
			t.Errorf("show = %q, faltou a linha de %s", out, label)
		}
	}
}

func TestShowContaOsItens(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend") // 1 revisor + 1 agente do new, 1 skill, 1 comando, 1 plugin

	out := h.mustRun("show", "backend")
	for _, want := range []string{"agentes  2", "skills  1", "comandos  1", "plugins  1"} {
		// O tabwriter alinha com dois espaços no mínimo.
		if !strings.Contains(normalize(out), normalize(want)) {
			t.Errorf("show = %q, faltou %q", out, want)
		}
	}
}

func TestShowPerfilIsolado(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")

	out := h.mustRun("show", "trabalho")
	if !strings.Contains(out, "isolados em "+h.store.DataPath("trabalho")) {
		t.Errorf("show = %q", out)
	}
	if !strings.Contains(out, "nenhuma — autentique") {
		t.Errorf("show deveria avisar que falta credencial: %q", out)
	}

	write(t, filepath.Join(h.store.DataPath("trabalho"), "opencode", "auth.json"), "{}")
	out = h.mustRun("show", "trabalho")
	if !strings.Contains(out, "auth.json") {
		t.Errorf("show deveria listar a credencial: %q", out)
	}
}

func TestShowMarcaOPerfilAtual(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out := h.mustRun("show", "backend"); strings.Contains(out, "perfil atual") {
		t.Errorf("nenhum perfil foi usado ainda: %q", out)
	}
	h.mustRun("backend")
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "perfil atual") {
		t.Errorf("show = %q", out)
	}
}

func TestShowAgentePadrao(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	// O "new" já grava default_agent.
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "agente padrão") {
		t.Errorf("show = %q", out)
	}

	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), `{}`)
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "(não definido)") {
		t.Errorf("show sem default_agent = %q", out)
	}
}

func TestShowRejeitaJSONInvalido(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{quebrado")

	if _, err := h.run("show", "backend"); err == nil {
		t.Fatal("esperava erro de JSON inválido")
	}
}

// normalize colapsa espaços para os testes não dependerem do alinhamento do
// tabwriter.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
