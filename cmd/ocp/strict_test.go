package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// strictKeys são as variáveis que o modo estrito precisa exportar. Elas são o
// contrato medido com o opencode 1.18.10 — ver profile.StrictEnv.
var strictKeys = []string{
	"OPENCODE_DISABLE_EXTERNAL_SKILLS",
	"OPENCODE_DISABLE_PROJECT_CONFIG",
}

func (h *harness) assertStrict(t *testing.T, want bool) {
	t.Helper()
	for _, key := range strictKeys {
		got := h.launcher.envValue(key)
		if want && got != "1" {
			t.Errorf("%s = %q, quer \"1\"", key, got)
		}
		if !want && got != "" {
			t.Errorf("%s = %q, quer vazio", key, got)
		}
	}
}

func TestLaunchSemModoEstritoNaoDefineNada(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("backend")
	h.assertStrict(t, false)
}

func TestFlagStrictLigaNoLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("--strict", "backend")
	h.assertStrict(t, true)
}

func TestMarcadorStrictLigaNoLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")

	if !h.store.Strict("backend") {
		t.Fatal("ocp new --strict não marcou o perfil")
	}
	h.mustRun("backend")
	h.assertStrict(t, true)
}

func TestEnvStrictLigaNoLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv("OCP_STRICT", "1")

	h.mustRun("backend")
	h.assertStrict(t, true)
}

func TestModoEstritoValeNoModoCompartilhado(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")

	// As duas coisas são ortogonais: --shared decide de onde vem a config,
	// --strict decide o que o opencode ignora ao subir do cwd.
	h.mustRun("--shared", "backend")
	h.assertStrict(t, true)
	if got := h.launcher.envValue(profile.EnvConfigDir); got == "" {
		t.Error("o modo compartilhado deveria continuar definindo OPENCODE_CONFIG_DIR")
	}
}

func TestNewStrictAvisaSobreSkillsEmAgents(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	// Uma skill instalada com "npx skills" dentro do perfil.
	writeSkillInAgents(t, h.store.Path("backend"), "revisao")

	out := h.mustRun("show", "backend")
	if !strings.Contains(out, "desligado") {
		t.Errorf("show sem estrito = %q", out)
	}

	if err := h.store.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}
	out = h.mustRun("show", "backend")
	if !strings.Contains(out, "não carregam") {
		t.Errorf("show com estrito = %q, quer avisar sobre .agents/skills", out)
	}
}

// fakeHomeComVazamento aponta o $HOME para um diretório com .claude dentro e
// entra nele: é o cenário em que o opencode trata o home como raiz do projeto.
func fakeHomeComVazamento(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude", "skills", "x", "SKILL.md"), "---\nname: x\n---\n")
	t.Setenv("HOME", home)

	chdir(t, home)
	// No macOS o TempDir vem por /var, link para /private/var; o CheckCwd
	// compara strings, então o $HOME precisa ser o caminho já resolvido.
	real, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", real)
}

func TestDoctorNaoAvisaDoCwdQuandoOPerfilEhEstrito(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "estrito", "--strict")
	h.mustRun("estrito")
	fakeHomeComVazamento(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if strings.Contains(out, "furando o isolamento") {
		t.Errorf("doctor = %q, quer silêncio: o modo estrito já fecha essa brecha", out)
	}
}

func TestDoctorAvisaDoCwdQuandoOPerfilNaoEhEstrito(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "normal")
	h.mustRun("normal")
	fakeHomeComVazamento(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if !strings.Contains(out, "furando o isolamento") {
		t.Errorf("doctor = %q, quer o aviso de vazamento", out)
	}
}

func TestDoctorAvisaSobreCustoDoModoEstrito(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")
	writeSkillInAgents(t, h.store.Path("backend"), "revisao")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if !strings.Contains(out, ".agents/skills") || !strings.Contains(out, "revisao") {
		t.Errorf("doctor = %q, quer avisar que a skill não carrega", out)
	}
}
