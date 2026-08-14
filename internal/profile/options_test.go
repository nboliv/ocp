package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStrictLigaEDesliga(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if s.Strict("backend") {
		t.Fatal("perfil novo não deveria nascer estrito")
	}
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}
	if !s.Strict("backend") {
		t.Error("Strict = false depois de ligar")
	}
	if err := s.SetStrict("backend", false); err != nil {
		t.Fatal(err)
	}
	if s.Strict("backend") {
		t.Error("Strict = true depois de desligar")
	}
	// Desligar duas vezes não é erro.
	if err := s.SetStrict("backend", false); err != nil {
		t.Errorf("desligar de novo: %v", err)
	}
}

func TestStrictViajaNoClone(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Clone("backend", "backend-v2"); err != nil {
		t.Fatal(err)
	}
	if !s.Strict("backend-v2") {
		t.Error("o clone não herdou o modo estrito; ele é um arquivo dentro do perfil")
	}
}

func TestStrictNaoAparaceNasListagens(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}

	// O marcador começa com ponto justamente para não virar item do perfil.
	for _, k := range AllKinds {
		entries, err := List(dir, k)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if filepath.Base(e.Path) == StrictMarker {
				t.Errorf("%s apareceu na listagem de %s", StrictMarker, k)
			}
		}
	}
}

func TestBinLeEEscreve(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if got := s.Bin("backend"); got != "" {
		t.Errorf("Bin = %q, quer vazio num perfil novo", got)
	}
	if err := s.SetBin("backend", "/opt/opencode-dev"); err != nil {
		t.Fatal(err)
	}
	if got := s.Bin("backend"); got != "/opt/opencode-dev" {
		t.Errorf("Bin = %q, quer /opt/opencode-dev", got)
	}
	if err := s.SetBin("backend", ""); err != nil {
		t.Fatal(err)
	}
	if got := s.Bin("backend"); got != "" {
		t.Errorf("Bin = %q depois de remover", got)
	}
}

func TestBinIgnoraComentarioDepoisDaPrimeiraLinha(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, BinMarker), "/opt/oc\n# build de teste\n")

	if got := s.Bin("backend"); got != "/opt/oc" {
		t.Errorf("Bin = %q, quer só a primeira linha", got)
	}
}

func TestBinDePerfilInexistenteEVazio(t *testing.T) {
	s := newTestStore(t)
	if got := s.Bin("fantasma"); got != "" {
		t.Errorf("Bin = %q, quer vazio", got)
	}
}

func TestListAgentSkills(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	if got, err := ListAgentSkills(dir); err != nil || len(got) != 0 {
		t.Fatalf("perfil novo: (%v, %v), quer lista vazia", got, err)
	}

	writeFile(t, filepath.Join(dir, AgentsSkillsDir, "revisao", SkillFile), "---\nname: revisao\n---\n")
	// Um diretório sem SKILL.md não conta: o instalador não o produziria.
	if err := os.MkdirAll(filepath.Join(dir, AgentsSkillsDir, "lixo"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := ListAgentSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "revisao" {
		t.Errorf("ListAgentSkills = %v, quer [revisao]", got)
	}
}
