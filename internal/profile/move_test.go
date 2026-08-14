package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveRenomeiaAgenteEDefaultAgent(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	dir, err := s.Move("backend", "api")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "api" {
		t.Errorf("dir = %q, quer terminar em api", dir)
	}
	if s.Exists("backend") {
		t.Error("o perfil antigo continua existindo")
	}

	agent := readFile(t, filepath.Join(dir, AgentDir, "api.md"))
	if !strings.Contains(agent, "name: api") {
		t.Errorf("frontmatter = %q, quer name: api", agent)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "backend.md")); err == nil {
		t.Error("o agente antigo não foi renomeado")
	}

	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["default_agent"] != "api" {
		t.Errorf("default_agent = %v, quer api", cfg["default_agent"])
	}
}

func TestMoveLevaOsDadosIsolados(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "pessoal")
	if err := s.SetDataIsolated("pessoal", true); err != nil {
		t.Fatal(err)
	}
	// Uma credencial de verdade: é o que não pode ficar para trás.
	writeFile(t, filepath.Join(s.DataPath("pessoal"), "opencode", "auth.json"), `{"a":1}`)

	if _, err := s.Move("pessoal", "privado"); err != nil {
		t.Fatal(err)
	}
	if !s.DataIsolated("privado") {
		t.Error("o perfil renomeado perdeu o isolamento de dados")
	}
	if got := CredentialsPresent(s.DataPath("privado")); len(got) != 1 {
		t.Errorf("credenciais em privado = %v, quer auth.json", got)
	}
	if _, err := os.Stat(s.DataPath("pessoal")); err == nil {
		t.Error("os dados antigos ficaram para trás e viraram órfãos com credencial")
	}
}

func TestMoveAtualizaOPerfilAtual(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Move("backend", "api"); err != nil {
		t.Fatal(err)
	}
	current, err := s.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current != "api" {
		t.Errorf("current = %q, quer api", current)
	}
}

func TestMoveDescartaOHomeSombra(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	shadow := s.HomePath("backend")
	if err := os.MkdirAll(shadow, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Move("backend", "api"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shadow); err == nil {
		t.Error("o HOME sombra antigo sobrou; ele é remontado no launch e não deve virar órfão")
	}
}

func TestMoveRecusaDestinoExistente(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	if _, err := s.Move("backend", "frontend"); err == nil {
		t.Fatal("quer erro ao renomear sobre um perfil existente")
	}
	// E nada pode ter sido mexido.
	if !s.Exists("backend") || !s.Exists("frontend") {
		t.Error("os perfis foram alterados apesar do erro")
	}
}

func TestMoveParaOMesmoNomeNaoFazNada(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if _, err := s.Move("backend", "backend"); err != nil {
		t.Fatalf("renomear para o mesmo nome deveria ser inócuo: %v", err)
	}
	if !s.Exists("backend") {
		t.Error("o perfil sumiu")
	}
}

func TestMoveRecusaOrigemInexistente(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Move("fantasma", "api"); err == nil {
		t.Error("quer erro ao renomear um perfil que não existe")
	}
}
