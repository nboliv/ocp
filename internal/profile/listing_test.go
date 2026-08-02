package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListAgentsWithAndWithoutFrontmatter(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	agentDir := filepath.Join(dir, AgentDir)

	writeFile(t, filepath.Join(agentDir, "revisor.md"),
		"---\nname: revisor\ndescription: Revisa PRs\n---\n\ncorpo\n")
	// Sem frontmatter: cai para o nome do arquivo, sem description.
	writeFile(t, filepath.Join(agentDir, "cru.md"), "# só markdown\n")
	// Com frontmatter, mas sem description.
	writeFile(t, filepath.Join(agentDir, "mudo.md"), "---\nmode: subagent\n---\n")
	// Ignorados: extensão errada, oculto e diretório.
	writeFile(t, filepath.Join(agentDir, "notas.txt"), "nada")
	writeFile(t, filepath.Join(agentDir, ".oculto.md"), "---\nname: oculto\n---\n")
	writeFile(t, filepath.Join(agentDir, "sub", "aninhado.md"), "---\nname: aninhado\n---\n")

	agents, err := ListAgents(dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []Agent{
		{Name: "backend", Description: "Agente principal do perfil backend"},
		{Name: "cru", Description: ""},
		{Name: "mudo", Description: ""},
		{Name: "revisor", Description: "Revisa PRs"},
	}
	if len(agents) != len(want) {
		t.Fatalf("agentes = %+v, quer %d itens", agents, len(want))
	}
	for i, w := range want {
		if agents[i].Name != w.Name || agents[i].Description != w.Description {
			t.Errorf("agente[%d] = {%q, %q}, quer {%q, %q}",
				i, agents[i].Name, agents[i].Description, w.Name, w.Description)
		}
		if agents[i].File == "" {
			t.Errorf("agente[%d] sem caminho de arquivo", i)
		}
	}
}

func TestListAgentsUsesFrontmatterNameOverFilename(t *testing.T) {
	s := newTestStore(t)
	dir := s.Path("perfil")
	writeFile(t, filepath.Join(dir, AgentDir, "arquivo.md"),
		"---\nname: nome-do-frontmatter\ndescription: x\n---\n")

	agents, err := ListAgents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 || agents[0].Name != "nome-do-frontmatter" {
		t.Fatalf("agentes = %+v", agents)
	}
}

func TestListAgentsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	// Perfil sem diretório agent/.
	dir := s.Path("vazio")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	agents, err := ListAgents(dir)
	if err != nil {
		t.Fatalf("perfil sem agent/ não deveria dar erro: %v", err)
	}
	if len(agents) != 0 {
		t.Errorf("agentes = %+v, quer vazio", agents)
	}

	// Diretório agent/ existente e vazio.
	dir = mustCreate(t, s, "novo")
	if err := os.Remove(filepath.Join(dir, AgentDir, "novo.md")); err != nil {
		t.Fatal(err)
	}
	agents, err = ListAgents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 0 {
		t.Errorf("agentes = %+v, quer vazio", agents)
	}
}

func TestListSkills(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	skillsDir := filepath.Join(dir, SkillsDir)

	writeFile(t, filepath.Join(skillsDir, "deploy", SkillFile),
		"---\nname: deploy\ndescription: Publica a aplicação\n---\n\npassos\n")
	// Sem description no frontmatter.
	writeFile(t, filepath.Join(skillsDir, "migrar", SkillFile), "---\nname: migrar\n---\n")
	// Sem frontmatter nenhum.
	writeFile(t, filepath.Join(skillsDir, "cru", SkillFile), "# instruções\n")
	// Diretório sem SKILL.md.
	writeFile(t, filepath.Join(skillsDir, "incompleta", "notas.md"), "x")
	// Arquivo solto e diretório oculto são ignorados.
	writeFile(t, filepath.Join(skillsDir, "README.md"), "x")
	writeFile(t, filepath.Join(skillsDir, ".cache", SkillFile), "---\nname: cache\n---\n")

	skills, err := ListSkills(dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []Skill{
		{Name: "cru", Description: "", HasManifest: true},
		{Name: "deploy", Description: "Publica a aplicação", HasManifest: true},
		{Name: "incompleta", Description: "", HasManifest: false},
		{Name: "migrar", Description: "", HasManifest: true},
	}
	if len(skills) != len(want) {
		t.Fatalf("skills = %+v, quer %d itens", skills, len(want))
	}
	for i, w := range want {
		got := skills[i]
		if got.Name != w.Name || got.Description != w.Description || got.HasManifest != w.HasManifest {
			t.Errorf("skill[%d] = %+v, quer %+v", i, got, w)
		}
	}
}

func TestListSkillsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	dir := s.Path("sem-skills")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	skills, err := ListSkills(dir)
	if err != nil {
		t.Fatalf("perfil sem skills/ não deveria dar erro: %v", err)
	}
	if len(skills) != 0 {
		t.Errorf("skills = %+v, quer vazio", skills)
	}

	dir = mustCreate(t, s, "novo")
	skills, err = ListSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 0 {
		t.Errorf("skills = %+v, quer vazio", skills)
	}
}

func TestListPlugins(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	pluginDir := filepath.Join(dir, PluginDir)

	writeFile(t, filepath.Join(pluginDir, "notify.js"), "export default {}\n")
	writeFile(t, filepath.Join(pluginDir, "hooks.ts"), "export default {}\n")
	writeFile(t, filepath.Join(pluginDir, "MAIUSCULO.TS"), "export default {}\n")
	// Ignorados.
	writeFile(t, filepath.Join(pluginDir, "README.md"), "x")
	writeFile(t, filepath.Join(pluginDir, ".oculto.js"), "x")
	writeFile(t, filepath.Join(pluginDir, "sub", "aninhado.js"), "x")

	plugins, err := ListPlugins(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"MAIUSCULO", "hooks", "notify"}
	if len(plugins) != len(want) {
		t.Fatalf("plugins = %+v, quer %v", plugins, want)
	}
	for i, w := range want {
		if plugins[i].Name != w {
			t.Errorf("plugin[%d] = %q, quer %q", i, plugins[i].Name, w)
		}
		if plugins[i].File == "" {
			t.Errorf("plugin[%d] sem caminho", i)
		}
	}
}

func TestListPluginsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	dir := s.Path("sem-plugins")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	plugins, err := ListPlugins(dir)
	if err != nil {
		t.Fatalf("perfil sem plugin/ não deveria dar erro: %v", err)
	}
	if len(plugins) != 0 {
		t.Errorf("plugins = %+v, quer vazio", plugins)
	}

	dir = mustCreate(t, s, "novo")
	plugins, err = ListPlugins(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 0 {
		t.Errorf("plugins = %+v, quer vazio", plugins)
	}
}
