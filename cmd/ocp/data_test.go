package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

// fakeDataHome aponta o XDG_DATA_HOME do processo para um diretório de teste e
// o devolve. Sem isso os testes de dados dependeriam do ambiente de quem roda.
func fakeDataHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	return dir
}

func TestPerfilPadraoCompartilhaOsDados(t *testing.T) {
	real := fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("backend")

	if got := h.launcher.envValue("XDG_DATA_HOME"); got != real {
		t.Errorf("XDG_DATA_HOME = %q, quer %q (dados compartilhados)", got, real)
	}
	if h.store.DataIsolated("backend") {
		t.Error("perfil criado sem flag não deveria isolar dados")
	}
}

func TestNewIsolateDataUsaDadosProprios(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	out := h.mustRun("new", "backend", "--isolate-data")

	if !strings.Contains(out, "dados isolados") {
		t.Errorf("a saída deveria explicar o isolamento: %q", out)
	}
	if !strings.Contains(out, "sem credenciais ainda") {
		t.Errorf("a saída deveria avisar que falta autenticar: %q", out)
	}

	h.mustRun("backend")
	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("backend"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, quer %q", got, want)
	}
	// O diretório precisa existir antes do opencode escrever nele.
	if info, err := os.Stat(h.store.DataPath("backend")); err != nil || !info.IsDir() {
		t.Errorf("diretório de dados ausente: %v", err)
	}
}

// Dois perfis isolados não podem se enxergar.
func TestPerfisIsoladosNaoCompartilhamDados(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")
	h.mustRun("new", "pessoal", "--isolate-data")

	h.mustRun("trabalho")
	trabalho := h.launcher.envValue("XDG_DATA_HOME")
	h.mustRun("pessoal")
	pessoal := h.launcher.envValue("XDG_DATA_HOME")

	if trabalho == pessoal {
		t.Fatalf("os dois perfis apontam para %q", trabalho)
	}
}

func TestImportIsolateDataHerdaAsCredenciais(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")

	out := h.mustRun("import", "lab", "--from", src, "--isolate-data")
	if !strings.Contains(out, "credenciais copiadas") {
		t.Errorf("a saída deveria citar as credenciais: %q", out)
	}

	got := filepath.Join(h.store.DataPath("lab"), "opencode", "auth.json")
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("credencial não foi semeada: %v", err)
	}
	if string(data) != `{"token":"real"}` {
		t.Errorf("credencial = %s", data)
	}
	// E o home real não foi tocado.
	if _, err := os.Stat(filepath.Join(real, "opencode", "auth.json")); err != nil {
		t.Errorf("credencial do home real sumiu: %v", err)
	}
}

func TestImportSemFlagCompartilhaDados(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")

	h.mustRun("import", "lab", "--from", src)
	if h.store.DataIsolated("lab") {
		t.Error("import sem flag não deveria isolar dados")
	}
}

func TestCloneHerdaOModoDeDados(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")
	write(t, filepath.Join(h.store.DataPath("trabalho"), "opencode", "auth.json"), `{"token":"trabalho"}`)

	out := h.mustRun("clone", "trabalho", "trabalho-v2")
	if !h.store.DataIsolated("trabalho-v2") {
		t.Fatalf("o clone deveria herdar o isolamento: %q", out)
	}
	// A credencial vem da origem, não do home real.
	data, err := os.ReadFile(filepath.Join(h.store.DataPath("trabalho-v2"), "opencode", "auth.json"))
	if err != nil {
		t.Fatalf("credencial não foi herdada: %v", err)
	}
	if string(data) != `{"token":"trabalho"}` {
		t.Errorf("credencial = %s, quer a da origem", data)
	}
}

func TestCloneComShareData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")

	h.mustRun("clone", "trabalho", "aberto", "--share-data")
	if h.store.DataIsolated("aberto") {
		t.Error("--share-data deveria desligar o isolamento herdado")
	}
	if !h.store.DataIsolated("trabalho") {
		t.Error("a origem não pode perder o isolamento")
	}
}

func TestCloneComIsolateDataAPartirDeCompartilhado(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("clone", "backend", "backend-isolado", "--isolate-data")

	if !h.store.DataIsolated("backend-isolado") {
		t.Fatal("--isolate-data não ligou o isolamento")
	}
	// Origem compartilhada: a credencial vem do home real.
	data, err := os.ReadFile(filepath.Join(h.store.DataPath("backend-isolado"), "opencode", "auth.json"))
	if err != nil {
		t.Fatalf("credencial não foi semeada: %v", err)
	}
	if string(data) != `{"token":"real"}` {
		t.Errorf("credencial = %s", data)
	}
}

func TestCloneRejeitaFlagsContraditorias(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	_, err := h.run("clone", "backend", "novo", "--isolate-data", "--share-data")
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "se contradizem") {
		t.Errorf("erro = %q", err.Error())
	}
}

func TestRemoveAvisaEApagaOsDadosIsolados(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")
	dados := h.store.DataPath("trabalho")
	write(t, filepath.Join(dados, "opencode", "auth.json"), "{}")

	// A confirmação tem que dizer que as credenciais vão junto.
	h.stdin.WriteString("n\n")
	out := h.mustRun("rm", "trabalho")
	if !strings.Contains(out, dados) || !strings.Contains(out, "credenciais") {
		t.Errorf("a confirmação deveria listar os dados: %q", out)
	}
	if _, err := os.Stat(dados); err != nil {
		t.Errorf("rm cancelado apagou os dados: %v", err)
	}

	h.mustRun("rm", "trabalho", "-f")
	if _, err := os.Stat(dados); !os.IsNotExist(err) {
		t.Error("os dados do perfil não foram apagados junto")
	}
}

func TestLaunchDefineOpencodeProfile(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("backend")
	if got := h.launcher.envValue(profile.EnvProfile); got != "backend" {
		t.Errorf("%s = %q, quer backend", profile.EnvProfile, got)
	}

	// Também no modo compartilhado: quem lê a variável não sabe do sandbox.
	h.mustRun("--shared", "backend")
	if got := h.launcher.envValue(profile.EnvProfile); got != "backend" {
		t.Errorf("%s no modo compartilhado = %q", profile.EnvProfile, got)
	}
}

// O isolamento de dados é ortogonal ao do HOME: quem marcou o perfil quer a
// conta separada mesmo rodando com a configuração global somada.
func TestSharedModeRespeitaIsolamentoDeDados(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")

	h.mustRun("--shared", "trabalho")
	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("trabalho"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, quer %q", got, want)
	}
}

func TestExecUsaOsDadosDoPerfil(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "trabalho", "--isolate-data")

	t.Setenv(cmdutil.EnvBin, "/bin/echo")
	h.mustRun("exec", "trabalho", "--", "/bin/echo", "oi")

	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("trabalho"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, quer %q", got, want)
	}
	if got := h.launcher.envValue(profile.EnvProfile); got != "trabalho" {
		t.Errorf("%s = %q", profile.EnvProfile, got)
	}
}
