package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(filepath.Join(t.TempDir(), "profiles"))
}

func mustCreate(t *testing.T, s *Store, name string) string {
	t.Helper()
	dir, err := s.Create(name)
	if err != nil {
		t.Fatalf("Create(%q): %v", name, err)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	return string(data)
}

func TestCreateGeneratesExpectedStructure(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	if want := s.Path("backend"); dir != want {
		t.Errorf("Create devolveu %q, quer %q", dir, want)
	}

	for _, sub := range []string{AgentDir, SkillsDir, PluginDir} {
		info, err := os.Stat(filepath.Join(dir, sub))
		if err != nil {
			t.Errorf("subdiretório %s não criado: %v", sub, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s não é diretório", sub)
		}
	}

	var cfg map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, ConfigFile))), &cfg); err != nil {
		t.Fatalf("opencode.json inválido: %v", err)
	}
	if cfg["default_agent"] != "backend" {
		t.Errorf(`default_agent = %v, quer "backend"`, cfg["default_agent"])
	}

	agentPath := filepath.Join(dir, AgentDir, "backend.md")
	fm := ParseFrontmatter([]byte(readFile(t, agentPath)))
	if got := fm.String("name"); got != "backend" {
		t.Errorf("frontmatter name = %q, quer %q", got, "backend")
	}
	if fm.String("description") == "" {
		t.Error("frontmatter description vazio no agente gerado")
	}
}

func TestCreateRejectsDuplicateAndInvalidNames(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if _, err := s.Create("backend"); err == nil {
		t.Fatal("Create duplicado deveria falhar")
	} else {
		var exists *ExistsError
		if !errors.As(err, &exists) {
			t.Errorf("erro = %T (%v), quer *ExistsError", err, err)
		}
	}

	for _, name := range []string{"", "  ", ".oculto", "a/b", "..", "."} {
		if _, err := s.Create(name); err == nil {
			t.Errorf("Create(%q) deveria falhar", name)
		}
	}
}

func TestListEmptyAndMissingRoot(t *testing.T) {
	s := newTestStore(t)

	// Raiz inexistente não é erro.
	names, err := s.List()
	if err != nil {
		t.Fatalf("List com raiz inexistente: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("List = %v, quer vazio", names)
	}

	// Raiz existente porém vazia.
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	names, err = s.List()
	if err != nil {
		t.Fatalf("List com raiz vazia: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("List = %v, quer vazio", names)
	}

	if _, err := s.Resolve("backend"); err == nil {
		t.Fatal("Resolve em raiz vazia deveria falhar")
	}
}

func TestListSortsAndIgnoresNonProfiles(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "frontend")
	mustCreate(t, s, "backend")

	// Arquivo solto e diretório oculto não são perfis.
	writeFile(t, filepath.Join(s.Root, "README.md"), "nope")
	if err := os.MkdirAll(filepath.Join(s.Root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}

	names, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(names, ","), "backend,frontend"; got != want {
		t.Errorf("List = %q, quer %q", got, want)
	}
}

func TestResolveMissingProfileSuggestsAvailable(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	_, err := s.Resolve("backendd")
	if err == nil {
		t.Fatal("Resolve de perfil inexistente deveria falhar")
	}
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("erro = %T (%v), quer *NotFoundError", err, err)
	}
	if got, want := strings.Join(nf.Available, ","), "backend,frontend"; got != want {
		t.Errorf("Available = %q, quer %q", got, want)
	}
	for _, want := range []string{`"backendd"`, "backend", "frontend", s.Root} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("mensagem %q não contém %q", err.Error(), want)
		}
	}
}

func TestResolveWithNoProfilesSuggestsNew(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Resolve("backend")
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "ocp new") {
		t.Errorf("mensagem %q deveria sugerir 'ocp new'", err.Error())
	}
}

func TestCloneCopiesAndRenamesAgent(t *testing.T) {
	s := newTestStore(t)
	src := mustCreate(t, s, "backend")

	// Conteúdo extra para conferir a cópia recursiva.
	writeFile(t, filepath.Join(src, SkillsDir, "deploy", SkillFile),
		"---\nname: deploy\ndescription: Faz deploy\n---\n\nconteúdo\n")
	writeFile(t, filepath.Join(src, PluginDir, "hooks.ts"), "export default {}\n")
	writeFile(t, filepath.Join(src, AgentDir, "revisor.md"),
		"---\nname: revisor\ndescription: Revisa código\n---\n")

	dstDir, err := s.Clone("backend", "backend-v2")
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if want := s.Path("backend-v2"); dstDir != want {
		t.Errorf("Clone devolveu %q, quer %q", dstDir, want)
	}

	// O agente principal foi renomeado; os demais ficaram intactos.
	if _, err := os.Stat(filepath.Join(dstDir, AgentDir, "backend.md")); !os.IsNotExist(err) {
		t.Error("agent/backend.md deveria ter sido renomeado")
	}
	renamed := filepath.Join(dstDir, AgentDir, "backend-v2.md")
	fm := ParseFrontmatter([]byte(readFile(t, renamed)))
	if got := fm.String("name"); got != "backend-v2" {
		t.Errorf("frontmatter name = %q, quer %q", got, "backend-v2")
	}
	if got := fm.String("mode"); got != "primary" {
		t.Errorf("clone não preservou o resto do frontmatter: mode = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstDir, AgentDir, "revisor.md")); err != nil {
		t.Errorf("agente secundário não foi copiado: %v", err)
	}

	// default_agent atualizado, resto do opencode.json preservado.
	var cfg map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dstDir, ConfigFile))), &cfg); err != nil {
		t.Fatalf("opencode.json inválido após clone: %v", err)
	}
	if cfg["default_agent"] != "backend-v2" {
		t.Errorf(`default_agent = %v, quer "backend-v2"`, cfg["default_agent"])
	}
	if cfg["$schema"] != "https://opencode.ai/config.json" {
		t.Errorf("clone perdeu $schema: %v", cfg["$schema"])
	}

	// Skills e plugins copiados.
	if got := readFile(t, filepath.Join(dstDir, PluginDir, "hooks.ts")); got != "export default {}\n" {
		t.Errorf("plugin não copiado corretamente: %q", got)
	}
	skills, err := List(dstDir, KindSkill)
	if err != nil || len(skills) != 1 || skills[0].Name != "deploy" {
		t.Errorf("skills após clone = %v (err=%v)", skills, err)
	}

	// A origem continua intacta.
	if _, err := os.Stat(filepath.Join(src, AgentDir, "backend.md")); err != nil {
		t.Errorf("clone alterou a origem: %v", err)
	}
}

func TestCloneErrors(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	if _, err := s.Clone("inexistente", "novo"); err == nil {
		t.Error("clone de origem inexistente deveria falhar")
	} else {
		var nf *NotFoundError
		if !errors.As(err, &nf) {
			t.Errorf("erro = %T, quer *NotFoundError", err)
		}
	}

	if _, err := s.Clone("backend", "frontend"); err == nil {
		t.Error("clone sobre perfil existente deveria falhar")
	}
	if _, err := s.Clone("backend", "a/b"); err == nil {
		t.Error("clone com nome inválido deveria falhar")
	}
	// Destino inválido não pode deixar lixo para trás.
	if names, _ := s.List(); len(names) != 2 {
		t.Errorf("perfis após clones falhos = %v, quer 2", names)
	}
}

func TestCloneWithoutMatchingAgentOrConfig(t *testing.T) {
	s := newTestStore(t)
	// Perfil montado à mão, sem agent/<nome>.md e sem opencode.json.
	dir := s.Path("solto")
	writeFile(t, filepath.Join(dir, AgentDir, "outro.md"), "sem frontmatter\n")

	dstDir, err := s.Clone("solto", "copia")
	if err != nil {
		t.Fatalf("Clone deveria tolerar perfil sem agente homônimo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, ConfigFile)); !os.IsNotExist(err) {
		t.Error("clone não deveria inventar um opencode.json")
	}
	if got := readFile(t, filepath.Join(dstDir, AgentDir, "outro.md")); got != "sem frontmatter\n" {
		t.Errorf("conteúdo copiado = %q", got)
	}
}

func TestCloneRejectsInvalidJSON(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, ConfigFile), "{ isso não é json")

	if _, err := s.Clone("backend", "backend-v2"); err == nil {
		t.Fatal("clone com opencode.json inválido deveria falhar")
	}
	if s.Exists("backend-v2") {
		t.Error("clone falho deveria remover o destino parcial")
	}
}

func TestCurrentRoundTrip(t *testing.T) {
	s := newTestStore(t)

	name, err := s.Current()
	if err != nil {
		t.Fatalf("Current sem registro: %v", err)
	}
	if name != "" {
		t.Errorf("Current = %q, quer vazio", name)
	}

	if err := s.SetCurrent("backend"); err != nil {
		t.Fatalf("SetCurrent: %v", err)
	}
	if name, err = s.Current(); err != nil || name != "backend" {
		t.Errorf("Current = %q (err=%v), quer %q", name, err, "backend")
	}

	// O arquivo .current não pode virar um perfil.
	if names, _ := s.List(); len(names) != 0 {
		t.Errorf("List = %v, quer vazio (.current deve ser ignorado)", names)
	}
}

func TestDefaultRootUsesEnv(t *testing.T) {
	t.Setenv(EnvProfilesDir, "/tmp/perfis-do-ocp")
	root, err := DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != "/tmp/perfis-do-ocp" {
		t.Errorf("DefaultRoot = %q", root)
	}

	t.Setenv(EnvProfilesDir, "")
	root, err = DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".config", "opencode-profiles"); root != want {
		t.Errorf("DefaultRoot = %q, quer %q", root, want)
	}

	t.Setenv(EnvProfilesDir, "~/perfis")
	root, err = DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "perfis"); root != want {
		t.Errorf("DefaultRoot com ~ = %q, quer %q", root, want)
	}
}
