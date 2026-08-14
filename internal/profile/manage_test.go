package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKindDirsCoverSingularAndPlural(t *testing.T) {
	// O opencode carrega tanto agent/ quanto agents/ — verificado com
	// "opencode agent list" no 1.18.5.
	want := map[Kind][]string{
		KindAgent:   {"agent", "agents"},
		KindSkill:   {"skill", "skills"},
		KindCommand: {"command", "commands"},
		KindPlugin:  {"plugin", "plugins"},
	}
	for k, dirs := range want {
		if got := strings.Join(k.Dirs(), ","); got != strings.Join(dirs, ",") {
			t.Errorf("%s.Dirs() = %q, quer %q", k, got, dirs)
		}
	}
}

func TestParseKind(t *testing.T) {
	for _, in := range []string{"agent", "agents", "AGENTS", " agentes "} {
		if k, err := ParseKind(in); err != nil || k != KindAgent {
			t.Errorf("ParseKind(%q) = %v, %v", in, k, err)
		}
	}
	if _, err := ParseKind("mcp"); err == nil {
		t.Error("ParseKind de tipo inválido deveria falhar")
	}
}

func TestListScansBothDirVariants(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	writeFile(t, filepath.Join(dir, "agent", "singular.md"), "---\nname: singular\n---\n")
	writeFile(t, filepath.Join(dir, "agents", "plural.md"), "---\nname: plural\n---\n")
	writeFile(t, filepath.Join(dir, "commands", "deploy.md"), "---\ndescription: Publica\n---\n")
	writeFile(t, filepath.Join(dir, "plugins", "extra.js"), "export default {}\n")
	writeFile(t, filepath.Join(dir, "skill", "antiga", SkillFile), "---\nname: antiga\n---\n")

	agents, err := List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range agents {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, ","); got != "backend,plural,singular" {
		t.Errorf("agentes = %q", got)
	}

	commands, err := List(dir, KindCommand)
	if err != nil || len(commands) != 1 || commands[0].Name != "deploy" {
		t.Errorf("comandos = %+v (err=%v)", commands, err)
	}
	if commands[0].Description != "Publica" {
		t.Errorf("description = %q", commands[0].Description)
	}

	plugins, err := List(dir, KindPlugin)
	if err != nil || len(plugins) != 1 || plugins[0].Name != "extra" {
		t.Errorf("plugins = %+v (err=%v)", plugins, err)
	}

	skills, err := List(dir, KindSkill)
	if err != nil || len(skills) != 1 || skills[0].Name != "antiga" {
		t.Errorf("skills = %+v (err=%v)", skills, err)
	}
}

func TestRemoveByNameAndFilename(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "arquivo.md"), "---\nname: nome-logico\n---\n")
	writeFile(t, filepath.Join(dir, SkillsDir, "deploy", SkillFile), "---\nname: deploy\n---\n")

	// Pelo nome do frontmatter.
	removed, err := Remove(dir, KindAgent, []string{"nome-logico"})
	if err != nil || len(removed) != 1 {
		t.Fatalf("Remove por nome lógico: %v (%v)", err, removed)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "arquivo.md")); !os.IsNotExist(err) {
		t.Error("arquivo do agente não foi removido")
	}

	// Skills somem com o diretório inteiro.
	if _, err := Remove(dir, KindSkill, []string{"deploy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, SkillsDir, "deploy")); !os.IsNotExist(err) {
		t.Error("diretório da skill não foi removido")
	}
}

func TestRemoveByFileStem(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "arquivo.md"), "---\nname: outro-nome\n---\n")

	if _, err := Remove(dir, KindAgent, []string{"arquivo"}); err != nil {
		t.Fatalf("Remove pelo nome do arquivo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "arquivo.md")); !os.IsNotExist(err) {
		t.Error("agente não foi removido pelo nome do arquivo")
	}
}

func TestRemoveIsAllOrNothing(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "revisor.md"), "---\nname: revisor\n---\n")

	_, err := Remove(dir, KindAgent, []string{"revisor", "fantasma"})
	if err == nil {
		t.Fatal("esperava erro para nome inexistente")
	}
	for _, want := range []string{"fantasma", "revisor", "backend"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não menciona %q", err.Error(), want)
		}
	}
	// Nada pode ter sido removido.
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "revisor.md")); err != nil {
		t.Error("revisor foi removido apesar do erro")
	}
}

func TestRemoveOnEmptyProfile(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	_, err := Remove(dir, KindPlugin, []string{"qualquer"})
	if err == nil {
		t.Fatal("esperava erro")
	}
	// O domínio devolve os dados, não a frase: quem sabe dizer "nenhum plugin"
	// em português é a CLI (ver cmd/ocp/text.go).
	var missing *EntriesNotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("erro = %T (%v), quer *EntriesNotFoundError", err, err)
	}
	if missing.Kind != KindPlugin {
		t.Errorf("Kind = %q, quer %q", missing.Kind, KindPlugin)
	}
	if len(missing.Missing) != 1 || missing.Missing[0] != "qualquer" {
		t.Errorf("Missing = %v", missing.Missing)
	}
	if len(missing.Available) != 0 {
		t.Errorf("Available = %v, quer vazio", missing.Available)
	}
}

func TestClear(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "revisor.md"), "---\nname: revisor\n---\n")
	writeFile(t, filepath.Join(dir, SkillsDir, "deploy", SkillFile), "---\nname: deploy\n---\n")
	writeFile(t, filepath.Join(dir, CommandDir, "commit.md"), "---\nname: commit\n---\n")
	writeFile(t, filepath.Join(dir, PluginDir, "hooks.ts"), "export default {}\n")

	// Só skills.
	removed, err := Clear(dir, KindSkill)
	if err != nil || len(removed) != 1 {
		t.Fatalf("Clear(skills) = %v, %v", removed, err)
	}
	if agents, _ := List(dir, KindAgent); len(agents) != 2 {
		t.Errorf("Clear(skills) mexeu nos agentes: %+v", agents)
	}

	// Tudo.
	removed, err = Clear(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 4 { // backend.md, revisor.md, commit.md, hooks.ts
		t.Errorf("Clear() removeu %d itens, quer 4: %v", len(removed), removed)
	}
	for _, k := range AllKinds {
		if entries, _ := List(dir, k); len(entries) != 0 {
			t.Errorf("%s ainda tem itens: %+v", k, entries)
		}
	}
	// O perfil e o opencode.json continuam de pé.
	if !s.Exists("backend") {
		t.Error("Clear apagou o perfil")
	}
	if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err != nil {
		t.Errorf("Clear apagou o opencode.json: %v", err)
	}
}

func TestDeleteProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}
	// Simula um HOME sombra já montado.
	shadow := s.HomePath("backend")
	writeFile(t, filepath.Join(shadow, ".config", "marcador"), "x")

	dir, err := s.Delete("backend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("diretório do perfil não foi removido")
	}
	if _, err := os.Stat(shadow); !os.IsNotExist(err) {
		t.Error("HOME sombra não foi removido junto")
	}
	if current, _ := s.Current(); current != "" {
		t.Errorf("current = %q, deveria ter sido limpo", current)
	}
	if names, _ := s.List(); strings.Join(names, ",") != "frontend" {
		t.Errorf("perfis = %v", names)
	}
}

func TestDeleteMissingProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	_, err := s.Delete("fantasma")
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("erro = %T (%v), quer *NotFoundError", err, err)
	}
	if !s.Exists("backend") {
		t.Error("Delete falho não pode remover outro perfil")
	}
}

func TestDeleteKeepsCurrentWhenOtherProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Delete("frontend"); err != nil {
		t.Fatal(err)
	}
	if current, _ := s.Current(); current != "backend" {
		t.Errorf("current = %q, quer backend", current)
	}
}

func TestHomePathIsNotAProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(s.HomePath("backend"), ".config", "x"), "y")

	names, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "backend" {
		t.Errorf("List = %v, o diretório de HOMEs sombra não pode aparecer", names)
	}
}

func TestImportCopiesConfigWithoutNodeModules(t *testing.T) {
	s := newTestStore(t)
	src := filepath.Join(t.TempDir(), "opencode")
	writeFile(t, filepath.Join(src, ConfigFile), `{"plugin":["superpowers"]}`)
	writeFile(t, filepath.Join(src, "agents", "commit.md"), "---\nname: commit\ndescription: Faz commit\n---\n")
	writeFile(t, filepath.Join(src, "skills", "graphify", SkillFile), "---\nname: graphify\n---\n")
	writeFile(t, filepath.Join(src, "plugins", "rtk.ts"), "export default {}\n")
	writeFile(t, filepath.Join(src, "node_modules", "pesado", "index.js"), "// 6MB")
	writeFile(t, filepath.Join(src, "package.json"), `{"dependencies":{}}`)

	dir, skipped, err := s.Import("lab", src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(skipped, ",") != "node_modules" {
		t.Errorf("skipped = %v, quer node_modules", skipped)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules")); !os.IsNotExist(err) {
		t.Error("node_modules foi copiado")
	}

	if got := readFile(t, filepath.Join(dir, ConfigFile)); !strings.Contains(got, "superpowers") {
		t.Errorf("opencode.json = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Errorf("package.json não copiado: %v", err)
	}

	agents, _ := List(dir, KindAgent)
	if len(agents) != 1 || agents[0].Name != "commit" {
		t.Errorf("agentes importados = %+v", agents)
	}
	skills, _ := List(dir, KindSkill)
	if len(skills) != 1 || skills[0].Name != "graphify" {
		t.Errorf("skills importadas = %+v", skills)
	}
	plugins, _ := List(dir, KindPlugin)
	if len(plugins) != 1 || plugins[0].Name != "rtk" {
		t.Errorf("plugins importados = %+v", plugins)
	}

	// Cada tipo tem um diretório onde escrever depois — mas só um. A origem
	// veio na forma plural, então a singular não é criada ao lado.
	for _, k := range AllKinds {
		if !hasKindDir(dir, k) {
			t.Errorf("nenhum diretório para %s após import", k)
		}
	}
	for _, sub := range []string{AgentDir, PluginDir} {
		if _, err := os.Stat(filepath.Join(dir, sub)); !os.IsNotExist(err) {
			t.Errorf("%s foi criado ao lado da forma plural importada", sub)
		}
	}
	// commands/ não veio na origem, então o padrão é criado.
	if info, err := os.Stat(filepath.Join(dir, CommandDir)); err != nil || !info.IsDir() {
		t.Errorf("diretório %s ausente após import", CommandDir)
	}
}

func TestImportErrors(t *testing.T) {
	s := newTestStore(t)
	src := filepath.Join(t.TempDir(), "opencode")
	writeFile(t, filepath.Join(src, ConfigFile), "{}")

	if _, _, err := s.Import("lab", filepath.Join(t.TempDir(), "nao-existe")); err == nil {
		t.Error("import de origem inexistente deveria falhar")
	}
	if _, _, err := s.Import("a/b", src); err == nil {
		t.Error("import com nome inválido deveria falhar")
	}

	if _, _, err := s.Import("lab", src); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.Import("lab", src)
	var exists *ExistsError
	if !errors.As(err, &exists) {
		t.Errorf("erro = %T (%v), quer *ExistsError", err, err)
	}
}

func TestImportRejectsOverlappingPaths(t *testing.T) {
	s := newTestStore(t)
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	// Importar a própria raiz de perfis criaria uma cópia dentro de si mesma.
	if _, _, err := s.Import("copia", s.Root); err == nil {
		t.Error("import de caminhos sobrepostos deveria falhar")
	}
}

func TestDefaultConfigDirRespectsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/opt/cfg")
	got, err := DefaultConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join("/opt/cfg", "opencode") {
		t.Errorf("DefaultConfigDir = %q", got)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	got, err = DefaultConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".config", "opencode"); got != want {
		t.Errorf("DefaultConfigDir = %q, quer %q", got, want)
	}
}
