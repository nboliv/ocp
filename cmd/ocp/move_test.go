package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

func TestMoveCommand(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("mv", "backend", "api")
	if !strings.Contains(out, "api") {
		t.Errorf("mv = %q", out)
	}
	if h.store.Exists("backend") || !h.store.Exists("api") {
		t.Error("o perfil não foi renomeado")
	}
	if !strings.Contains(h.mustRun("list"), "api") {
		t.Error("o perfil renomeado não aparece no list")
	}
}

func TestMoveCommandRecusaDestinoExistente(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	if out, err := h.run("mv", "backend", "frontend"); err == nil {
		t.Fatalf("quer erro ao renomear sobre um perfil existente\n%s", out)
	}
}

func TestMoveCommandRecusaNomeInvalido(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out, err := h.run("mv", "backend", "../fuga"); err == nil {
		t.Fatalf("quer erro: o nome escaparia da raiz dos perfis\n%s", out)
	}
}

func TestMoveMantemOPerfilAbrivel(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("mv", "backend", "api")

	h.mustRun("api")
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != h.store.Path("api") {
		t.Errorf("perfil aberto = %s, quer api", target)
	}
}

func TestRemoveDryRunNaoApaga(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("rm", "backend", "--dry-run")
	if !strings.Contains(out, "nada foi apagado") {
		t.Errorf("rm --dry-run = %q", out)
	}
	if !h.store.Exists("backend") {
		t.Fatal("--dry-run apagou o perfil")
	}
}

func TestClearDryRunNaoApaga(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	dir := h.store.Path("backend")
	write(t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\n---\n")

	out := h.mustRun("clear", "backend", "--dry-run")
	if !strings.Contains(out, "nada foi apagado") {
		t.Errorf("clear --dry-run = %q", out)
	}
	entries, err := profile.List(dir, profile.KindSkill)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("skills = %d, quer 1: --dry-run não pode apagar", len(entries))
	}
}

func TestBinarioPorPerfilVenceOPadrao(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := h.store.SetBin("backend", "/bin/ls"); err != nil {
		t.Fatal(err)
	}

	h.mustRun("backend")
	if h.launcher.bin != "/bin/ls" {
		t.Errorf("bin = %q, quer o binário fixado pelo perfil", h.launcher.bin)
	}

	// E o perfil sem marcador continua no binário padrão do ambiente.
	h.mustRun("new", "frontend")
	h.mustRun("frontend")
	if h.launcher.bin != "/bin/echo" {
		t.Errorf("bin = %q, quer /bin/echo", h.launcher.bin)
	}
}

func TestBinarioPorPerfilInexistenteFalha(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := h.store.SetBin("backend", "/nao/existe/opencode"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("backend")
	if err == nil {
		t.Fatalf("quer erro quando o binário fixado sumiu\n%s", out)
	}
	if h.launcher.called {
		t.Error("não deveria ter lançado nada")
	}
}
