package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// chdir entra em dir e volta ao diretório original no fim do teste.
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

// writeSkillInAgents cria uma skill em <perfil>/.agents/skills, como faria o
// "npx skills add -g" rodando sob o HOME sombra.
func writeSkillInAgents(t *testing.T, profileDir, name string) {
	t.Helper()
	write(t, filepath.Join(profileDir, profile.AgentsSkillsDir, name, profile.SkillFile),
		"---\nname: "+name+"\ndescription: skill de teste\n---\n\ncorpo\n")
}

func TestBindEscolheOPerfilSemArgumentos(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")
	// O último usado é o frontend: o vínculo tem que vencer isso.
	h.mustRun("frontend")

	projeto := t.TempDir()
	chdir(t, projeto)
	h.mustRun("bind", "backend")

	h.launcher.called = false
	h.mustRun()

	if !h.launcher.called {
		t.Fatal("o vínculo deveria abrir o perfil direto, sem menu")
	}
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != h.store.Path("backend") {
		t.Errorf("perfil aberto = %s, quer backend", target)
	}
}

func TestBindValeEmSubdiretorio(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	projeto := t.TempDir()
	chdir(t, projeto)
	h.mustRun("bind", "backend")

	sub := filepath.Join(projeto, "src", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, sub)

	out := h.mustRun("bind")
	if !strings.Contains(out, "backend") {
		t.Errorf("bind = %q, quer encontrar o vínculo da raiz", out)
	}
}

func TestBindRecusaPerfilInexistente(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())

	out, err := h.run("bind", "fantasma")
	if err == nil {
		t.Fatalf("quer erro ao vincular a um perfil que não existe\n%s", out)
	}
}

func TestBindSemVinculo(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())

	out := h.mustRun("bind")
	if !strings.Contains(out, "nenhum vínculo") {
		t.Errorf("bind = %q", out)
	}
}

func TestBindRemove(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	projeto := t.TempDir()
	chdir(t, projeto)
	h.mustRun("bind", "backend")

	out := h.mustRun("bind", "--rm")
	if !strings.Contains(out, "removido") {
		t.Errorf("bind --rm = %q", out)
	}
	if _, err := os.Stat(filepath.Join(projeto, profile.BindFile)); err == nil {
		t.Error("o arquivo de vínculo continua no disco")
	}
}

func TestVinculoQuebradoNaoAbreOMenu(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	projeto := t.TempDir()
	chdir(t, projeto)
	h.mustRun("bind", "backend")

	// O perfil some por fora, como num "ocp rm" feito em outra aba.
	if _, err := h.store.Delete("backend"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run()
	if err == nil {
		t.Fatalf("quer erro explícito, não o menu interativo\n%s", out)
	}
	if !strings.Contains(err.Error(), "backend") {
		t.Errorf("erro = %v, quer citar o perfil do vínculo", err)
	}
}

func TestEnvOCPProfileEscolheOPerfil(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	chdir(t, t.TempDir())
	t.Setenv(profile.EnvSelect, "backend")

	h.mustRun()

	if !h.launcher.called {
		t.Fatal("OCP_PROFILE deveria abrir o perfil sem menu")
	}
}

func TestDoctorReprovaVinculoQuebrado(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	projeto := t.TempDir()
	chdir(t, projeto)
	h.mustRun("bind", "backend")
	if _, err := h.store.Delete("backend"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err == nil {
		t.Fatalf("um vínculo apontando para o vazio é erro\n%s", out)
	}
}
