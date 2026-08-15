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

	writeFile(t, filepath.Join(agentDir, "reviewer.md"),
		"---\nname: reviewer\ndescription: Reviews PRs\n---\n\nbody\n")
	// No frontmatter: falls back to the file name, with no description.
	writeFile(t, filepath.Join(agentDir, "raw.md"), "# just markdown\n")
	// With frontmatter, but no description.
	writeFile(t, filepath.Join(agentDir, "mute.md"), "---\nmode: subagent\n---\n")
	// Ignored: wrong extension, hidden, and a directory.
	writeFile(t, filepath.Join(agentDir, "notes.txt"), "nothing")
	writeFile(t, filepath.Join(agentDir, ".hidden.md"), "---\nname: hidden\n---\n")
	writeFile(t, filepath.Join(agentDir, "sub", "nested.md"), "---\nname: nested\n---\n")

	agents, err := List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}

	want := []Entry{
		{Name: "backend", Description: "Main agent of the backend profile"},
		{Name: "mute", Description: ""},
		{Name: "raw", Description: ""},
		{Name: "reviewer", Description: "Reviews PRs"},
	}
	if len(agents) != len(want) {
		t.Fatalf("agents = %+v, want %d items", agents, len(want))
	}
	for i, w := range want {
		if agents[i].Name != w.Name || agents[i].Description != w.Description {
			t.Errorf("agent[%d] = {%q, %q}, want {%q, %q}",
				i, agents[i].Name, agents[i].Description, w.Name, w.Description)
		}
		if agents[i].Path == "" {
			t.Errorf("agent[%d] has no file path", i)
		}
		if agents[i].IsDir {
			t.Errorf("agent[%d] marked as a directory", i)
		}
	}
}

func TestListAgentsUsesFrontmatterNameOverFilename(t *testing.T) {
	s := newTestStore(t)
	dir := s.Path("profile")
	writeFile(t, filepath.Join(dir, AgentDir, "file.md"),
		"---\nname: frontmatter-name\ndescription: x\n---\n")

	agents, err := List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 || agents[0].Name != "frontmatter-name" {
		t.Fatalf("agents = %+v", agents)
	}
}

func TestListAgentsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	// A profile with no agent/ directory.
	dir := s.Path("empty")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	agents, err := List(dir, KindAgent)
	if err != nil {
		t.Fatalf("a profile without agent/ should not error: %v", err)
	}
	if len(agents) != 0 {
		t.Errorf("agents = %+v, want empty", agents)
	}

	// An existing but empty agent/ directory.
	dir = mustCreate(t, s, "new")
	if err := os.Remove(filepath.Join(dir, AgentDir, "new.md")); err != nil {
		t.Fatal(err)
	}
	agents, err = List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 0 {
		t.Errorf("agents = %+v, want empty", agents)
	}
}

func TestListSkills(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	skillsDir := filepath.Join(dir, SkillsDir)

	writeFile(t, filepath.Join(skillsDir, "deploy", SkillFile),
		"---\nname: deploy\ndescription: Publishes the application\n---\n\nsteps\n")
	// No description in the frontmatter.
	writeFile(t, filepath.Join(skillsDir, "migrate", SkillFile), "---\nname: migrate\n---\n")
	// No frontmatter at all.
	writeFile(t, filepath.Join(skillsDir, "raw", SkillFile), "# instructions\n")
	// A directory with no SKILL.md.
	writeFile(t, filepath.Join(skillsDir, "incomplete", "notes.md"), "x")
	// A loose file and a hidden directory are ignored.
	writeFile(t, filepath.Join(skillsDir, "README.md"), "x")
	writeFile(t, filepath.Join(skillsDir, ".cache", SkillFile), "---\nname: cache\n---\n")

	skills, err := List(dir, KindSkill)
	if err != nil {
		t.Fatal(err)
	}

	want := []Entry{
		{Name: "deploy", Description: "Publishes the application", HasManifest: true},
		{Name: "incomplete", Description: "", HasManifest: false},
		{Name: "migrate", Description: "", HasManifest: true},
		{Name: "raw", Description: "", HasManifest: true},
	}
	if len(skills) != len(want) {
		t.Fatalf("skills = %+v, want %d items", skills, len(want))
	}
	for i, w := range want {
		got := skills[i]
		if got.Name != w.Name || got.Description != w.Description || got.HasManifest != w.HasManifest {
			t.Errorf("skill[%d] = %+v, want %+v", i, got, w)
		}
		// Skill is the only kind whose item is a directory: that is what rm
		// deletes.
		if !got.IsDir {
			t.Errorf("skill[%d] not marked as a directory", i)
		}
	}
}

func TestListSkillsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	dir := s.Path("no-skills")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	skills, err := List(dir, KindSkill)
	if err != nil {
		t.Fatalf("a profile without skills/ should not error: %v", err)
	}
	if len(skills) != 0 {
		t.Errorf("skills = %+v, want empty", skills)
	}

	dir = mustCreate(t, s, "new")
	skills, err = List(dir, KindSkill)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 0 {
		t.Errorf("skills = %+v, want empty", skills)
	}
}

func TestListPlugins(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	pluginDir := filepath.Join(dir, PluginDir)

	writeFile(t, filepath.Join(pluginDir, "notify.js"), "export default {}\n")
	writeFile(t, filepath.Join(pluginDir, "hooks.ts"), "export default {}\n")
	writeFile(t, filepath.Join(pluginDir, "UPPERCASE.TS"), "export default {}\n")
	// Ignored.
	writeFile(t, filepath.Join(pluginDir, "README.md"), "x")
	writeFile(t, filepath.Join(pluginDir, ".hidden.js"), "x")
	writeFile(t, filepath.Join(pluginDir, "sub", "nested.js"), "x")

	plugins, err := List(dir, KindPlugin)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"UPPERCASE", "hooks", "notify"}
	if len(plugins) != len(want) {
		t.Fatalf("plugins = %+v, want %v", plugins, want)
	}
	for i, w := range want {
		if plugins[i].Name != w {
			t.Errorf("plugin[%d] = %q, want %q", i, plugins[i].Name, w)
		}
		if plugins[i].Path == "" {
			t.Errorf("plugin[%d] has no path", i)
		}
	}
}

func TestListPluginsEmptyAndMissingDir(t *testing.T) {
	s := newTestStore(t)

	dir := s.Path("no-plugins")
	writeFile(t, filepath.Join(dir, ConfigFile), "{}")
	plugins, err := List(dir, KindPlugin)
	if err != nil {
		t.Fatalf("a profile without plugin/ should not error: %v", err)
	}
	if len(plugins) != 0 {
		t.Errorf("plugins = %+v, want empty", plugins)
	}

	dir = mustCreate(t, s, "new")
	plugins, err = List(dir, KindPlugin)
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 0 {
		t.Errorf("plugins = %+v, want empty", plugins)
	}
}
