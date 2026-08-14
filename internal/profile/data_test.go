package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPerfilCompartilhaDadosPorPadrao(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if s.DataIsolated("backend") {
		t.Error("perfil novo não deveria isolar dados")
	}
	if _, err := os.Stat(s.DataPath("backend")); !os.IsNotExist(err) {
		t.Error("perfil compartilhado não deveria ter diretório de dados")
	}
}

func TestSetDataIsolated(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatalf("ligar: %v", err)
	}
	if !s.DataIsolated("backend") {
		t.Error("DataIsolated = false depois de ligar")
	}
	if info, err := os.Stat(s.DataPath("backend")); err != nil || !info.IsDir() {
		t.Errorf("diretório de dados não foi criado: %v", err)
	}
	// O marcador explica a si mesmo: quem topar com ele no perfil entende.
	if got := readFile(t, filepath.Join(dir, DataMarker)); !strings.Contains(got, s.DataPath("backend")) {
		t.Errorf("marcador = %q, deveria citar o diretório de dados", got)
	}

	// Desligar preserva os dados: religar tem que reencontrá-los.
	writeFile(t, filepath.Join(s.DataPath("backend"), "opencode", "auth.json"), "{}")
	if err := s.SetDataIsolated("backend", false); err != nil {
		t.Fatalf("desligar: %v", err)
	}
	if s.DataIsolated("backend") {
		t.Error("DataIsolated = true depois de desligar")
	}
	if _, err := os.Stat(filepath.Join(s.DataPath("backend"), "opencode", "auth.json")); err != nil {
		t.Errorf("desligar o isolamento não pode apagar os dados: %v", err)
	}
}

func TestSetDataIsolatedEIdempotente(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	for i := 0; i < 2; i++ {
		if err := s.SetDataIsolated("backend", true); err != nil {
			t.Fatalf("ligar %d: %v", i, err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := s.SetDataIsolated("backend", false); err != nil {
			t.Fatalf("desligar %d: %v", i, err)
		}
	}
}

func TestSetDataIsolatedEmPerfilInexistente(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetDataIsolated("nope", true); err == nil {
		t.Fatal("esperava erro")
	}
	if s.DataIsolated("nope") || s.DataIsolated("../fuga") {
		t.Error("DataIsolated deveria ser falso para perfil inválido ou inexistente")
	}
}

// O marcador viaja na cópia: clonar um perfil isolado dá um perfil isolado.
func TestCloneHerdaIsolamentoDeDados(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Clone("backend", "backend-v2"); err != nil {
		t.Fatal(err)
	}
	if !s.DataIsolated("backend-v2") {
		t.Error("o clone deveria herdar o isolamento de dados")
	}
	// Mas não os dados em si: cada perfil tem o seu diretório.
	if s.DataPath("backend-v2") == s.DataPath("backend") {
		t.Error("os dois perfis apontam para o mesmo diretório de dados")
	}
}

func TestDeleteRemoveOsDadosIsolados(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.DataPath("backend"), "opencode", "auth.json"), "{}")

	if _, err := s.Delete("backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.DataPath("backend")); !os.IsNotExist(err) {
		t.Error("os dados do perfil deveriam ter sido apagados junto")
	}
}

func TestSeedCredentials(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	// O auth.json do OpenCode é 0600 e tem que continuar sendo.
	authSrc := filepath.Join(src, "opencode", "auth.json")
	writeFile(t, authSrc, `{"token":"x"}`)
	if err := os.Chmod(authSrc, 0o600); err != nil {
		t.Fatal(err)
	}
	// account.json não existe na origem: ausência não é erro.

	copied, err := SeedCredentials(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(copied, ",") != "auth.json" {
		t.Errorf("copiados = %v, quer [auth.json]", copied)
	}

	authDst := filepath.Join(dst, "opencode", "auth.json")
	if got := readFile(t, authDst); got != `{"token":"x"}` {
		t.Errorf("conteúdo = %q", got)
	}
	info, err := os.Stat(authDst)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("permissão = %o, quer 600", perm)
	}
}

func TestSeedCredentialsNaoSobrescreve(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "opencode", "auth.json"), "origem")
	writeFile(t, filepath.Join(dst, "opencode", "auth.json"), "destino")

	copied, err := SeedCredentials(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 0 {
		t.Errorf("copiados = %v, não deveria sobrescrever credencial existente", copied)
	}
	if got := readFile(t, filepath.Join(dst, "opencode", "auth.json")); got != "destino" {
		t.Errorf("credencial do destino = %q, foi sobrescrita", got)
	}
}

func TestSeedCredentialsIgnoraOrigemIgualAoDestino(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "opencode", "auth.json"), "x")

	copied, err := SeedCredentials(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 0 {
		t.Errorf("copiados = %v, quer nenhum", copied)
	}
}

func TestCredentialsPresent(t *testing.T) {
	dir := t.TempDir()
	if got := CredentialsPresent(dir); len(got) != 0 {
		t.Errorf("diretório vazio = %v", got)
	}
	writeFile(t, filepath.Join(dir, "opencode", "account.json"), "{}")
	writeFile(t, filepath.Join(dir, "opencode", "auth.json"), "{}")

	// A ordem segue CredentialFiles, não a do disco.
	if got := strings.Join(CredentialsPresent(dir), ","); got != "auth.json,account.json" {
		t.Errorf("CredentialsPresent = %q", got)
	}
}

func TestDefaultDataHomeRespeitaXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/dados/meus")
	got, err := DefaultDataHome()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/dados/meus" {
		t.Errorf("DefaultDataHome = %q", got)
	}

	t.Setenv("XDG_DATA_HOME", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("sem home")
	}
	got, err = DefaultDataHome()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); got != want {
		t.Errorf("DefaultDataHome = %q, quer %q", got, want)
	}
}

func TestOrphans(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}

	if orphans, err := s.Orphans(); err != nil || len(orphans) != 0 {
		t.Fatalf("Orphans = %v, %v — nada foi apagado ainda", orphans, err)
	}

	// Um "rm -rf" no perfil, por fora do ocp, deixa os dois para trás.
	writeFile(t, filepath.Join(s.HomePath("backend"), ".config", "marcador"), "x")
	if err := os.RemoveAll(s.Path("backend")); err != nil {
		t.Fatal(err)
	}

	orphans, err := s.Orphans()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{s.DataPath("backend"), s.HomePath("backend")}
	if strings.Join(orphans, ",") != strings.Join(want, ",") {
		t.Errorf("Orphans = %v, quer %v", orphans, want)
	}
}
