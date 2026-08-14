package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

// Com o ambiente vindo do checkCtx, cada checagem roda sozinha: dá para
// descrever o diretório de trabalho e o home em vez de mudar os do processo de
// teste, que é global e não sobrevive a testes em paralelo.
func TestChecagensRodamIsoladas(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	t.Run("cwd dentro do home sem repositório vaza", func(t *testing.T) {
		home := t.TempDir()
		// O opencode subiria daqui até o home e o trataria como projeto.
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		dentro := filepath.Join(home, "sem-repo")
		if err := os.MkdirAll(dentro, 0o755); err != nil {
			t.Fatal(err)
		}

		r := &report{}
		checkCwd(&checkCtx{Store: h.store, Cwd: dentro, RealHome: home}, r)
		if r.warns != 1 {
			t.Fatalf("avisos = %d, quer 1: %+v", r.warns, r.checks)
		}
		if !strings.Contains(r.checks[0].Message, "raiz do projeto") {
			t.Errorf("aviso = %q", r.checks[0].Message)
		}
	})

	t.Run("cwd fora do home não vaza", func(t *testing.T) {
		r := &report{}
		checkCwd(&checkCtx{Store: h.store, Cwd: t.TempDir(), RealHome: t.TempDir()}, r)
		if r.warns != 0 || r.fails != 0 {
			t.Errorf("checagem reclamou de um cwd fora do home: %+v", r.checks)
		}
	})

	t.Run("sem cwd a checagem não roda", func(t *testing.T) {
		r := &report{}
		checkCwd(&checkCtx{Store: h.store}, r)
		if len(r.checks) != 0 {
			t.Errorf("checagem opinou sem saber onde está: %+v", r.checks)
		}
	})

	t.Run("checkRoot publica os perfis para as seguintes", func(t *testing.T) {
		c := &checkCtx{Store: h.store}
		checkRoot(c, &report{})
		if len(c.Names) != 1 || c.Names[0] != "backend" {
			t.Errorf("Names = %v", c.Names)
		}
	})
}

func TestDoctorInstalacaoSa(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor reprovou uma instalação sã: %v\n%s", err, out)
	}
	if strings.Contains(out, "[erro") {
		t.Errorf("doctor = %q", out)
	}
	for _, want := range []string{"opencode em ", "1 perfil em ", "backend", "dados compartilhados"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor = %q, faltou %q", out, want)
		}
	}
}

func TestDoctorSemPerfis(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("não ter perfis não é erro: %v", err)
	}
	if !strings.Contains(out, "[aviso") || !strings.Contains(out, "ocp new") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorSemOBinario(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv(cmdutil.EnvBin, "/nao/existe/opencode")

	out, err := h.run("doctor")
	if err == nil {
		t.Fatal("doctor deveria reprovar sem o binário")
	}
	if !strings.Contains(out, "[erro") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(err.Error(), "1 erro") {
		t.Errorf("resumo = %q", err.Error())
	}
}

func TestDoctorDetectaJSONInvalido(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{quebrado")

	out, err := h.run("doctor")
	if err == nil {
		t.Fatal("doctor deveria reprovar com opencode.json inválido")
	}
	if !strings.Contains(out, "[erro") || !strings.Contains(out, "backend") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorAvisaSobrePerfilSemConfig(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := os.Remove(filepath.Join(h.store.Path("backend"), profile.ConfigFile)); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("um perfil sem opencode.json é aviso, não erro: %v", err)
	}
	if !strings.Contains(out, "sem "+profile.ConfigFile) {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorAvisaDadosIsoladosSemCredencial(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("falta de credencial é aviso, não erro: %v", err)
	}
	if !strings.Contains(out, "ainda sem credenciais") {
		t.Errorf("doctor = %q", out)
	}

	// Com credencial o aviso some.
	write(t, filepath.Join(h.store.DataPath("trabalho"), "opencode", "auth.json"), "{}")
	out = h.mustRun("doctor")
	if strings.Contains(out, "ainda sem credenciais") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(out, "dados isolados em") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorDetectaOrfaos(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")
	h.mustRun("new", "backend")
	dados := h.store.DataPath("trabalho")

	// Um "rm -rf" no perfil, por fora do ocp.
	if err := os.RemoveAll(h.store.Path("trabalho")); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("órfão é aviso, não erro: %v", err)
	}
	if !strings.Contains(out, dados) || !strings.Contains(out, "não existem mais") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(out, "credenciais") {
		t.Errorf("doctor deveria explicar por que o órfão importa: %q", out)
	}
}

func TestDoctorAvisaPerfilAtualInexistente(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("backend")
	if err := os.RemoveAll(h.store.Path("backend")); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("erro inesperado: %v\n%s", err, out)
	}
	if !strings.Contains(out, "não existe mais") {
		t.Errorf("doctor = %q", out)
	}
}
