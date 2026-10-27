package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKindDirsCoverSingularAndPlural(t *testing.T) {
	// opencode loads agent/ as well as agents/ — verified with
	// "opencode agent list" on 1.18.5.
	want := map[Kind][]string{
		KindAgent:   {"agent", "agents"},
		KindSkill:   {"skill", "skills"},
		KindCommand: {"command", "commands"},
		KindPlugin:  {"plugin", "plugins"},
	}
	for k, dirs := range want {
		if got := strings.Join(k.Dirs(), ","); got != strings.Join(dirs, ",") {
			t.Errorf("%s.Dirs() = %q, want %q", k, got, dirs)
		}
	}
}

func TestParseKind(t *testing.T) {
	for _, in := range []string{"agent", "agents", "AGENTS", " agents "} {
		if k, err := ParseKind(in); err != nil || k != KindAgent {
			t.Errorf("ParseKind(%q) = %v, %v", in, k, err)
		}
	}
	if _, err := ParseKind("mcp"); err == nil {
		t.Error("ParseKind of an invalid kind should fail")
	}
}

func TestListScansBothDirVariants(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	writeFile(t, filepath.Join(dir, "agent", "singular.md"), "---\nname: singular\n---\n")
	writeFile(t, filepath.Join(dir, "agents", "plural.md"), "---\nname: plural\n---\n")
	writeFile(t, filepath.Join(dir, "commands", "deploy.md"), "---\ndescription: Publishes\n---\n")
	writeFile(t, filepath.Join(dir, "plugins", "extra.js"), "export default {}\n")
	writeFile(t, filepath.Join(dir, "skill", "legacy", SkillFile), "---\nname: legacy\n---\n")

	agents, err := List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range agents {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, ","); got != "backend,plural,singular" {
		t.Errorf("agents = %q", got)
	}

	commands, err := List(dir, KindCommand)
	if err != nil || len(commands) != 1 || commands[0].Name != "deploy" {
		t.Errorf("commands = %+v (err=%v)", commands, err)
	}
	if commands[0].Description != "Publishes" {
		t.Errorf("description = %q", commands[0].Description)
	}

	plugins, err := List(dir, KindPlugin)
	if err != nil || len(plugins) != 1 || plugins[0].Name != "extra" {
		t.Errorf("plugins = %+v (err=%v)", plugins, err)
	}

	skills, err := List(dir, KindSkill)
	if err != nil || len(skills) != 1 || skills[0].Name != "legacy" {
		t.Errorf("skills = %+v (err=%v)", skills, err)
	}
}

func TestRemoveByNameAndFilename(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "file.md"), "---\nname: logical-name\n---\n")
	writeFile(t, filepath.Join(dir, SkillsDir, "deploy", SkillFile), "---\nname: deploy\n---\n")

	// By the frontmatter name.
	removed, err := Remove(dir, KindAgent, []string{"logical-name"})
	if err != nil || len(removed) != 1 {
		t.Fatalf("Remove by logical name: %v (%v)", err, removed)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "file.md")); !os.IsNotExist(err) {
		t.Error("the agent file was not removed")
	}

	// Skills go away with the whole directory.
	if _, err := Remove(dir, KindSkill, []string{"deploy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, SkillsDir, "deploy")); !os.IsNotExist(err) {
		t.Error("the skill directory was not removed")
	}
}

func TestRemoveByFileStem(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "file.md"), "---\nname: another-name\n---\n")

	if _, err := Remove(dir, KindAgent, []string{"file"}); err != nil {
		t.Fatalf("Remove by file name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "file.md")); !os.IsNotExist(err) {
		t.Error("the agent was not removed by its file name")
	}
}

func TestRemoveIsAllOrNothing(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "reviewer.md"), "---\nname: reviewer\n---\n")

	_, err := Remove(dir, KindAgent, []string{"reviewer", "ghost"})
	if err == nil {
		t.Fatal("expected an error for a missing name")
	}
	for _, want := range []string{"ghost", "reviewer", "backend"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
	// Nothing may have been removed.
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "reviewer.md")); err != nil {
		t.Error("reviewer was removed despite the error")
	}
}

func TestRemoveOnEmptyProfile(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	_, err := Remove(dir, KindPlugin, []string{"anything"})
	if err == nil {
		t.Fatal("expected an error")
	}
	// The domain returns the data, not the sentence: the one that knows how to
	// say "no plugins" is the CLI (see internal/cli/text.go).
	var missing *EntriesNotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("error = %T (%v), want *EntriesNotFoundError", err, err)
	}
	if missing.Kind != KindPlugin {
		t.Errorf("Kind = %q, want %q", missing.Kind, KindPlugin)
	}
	if len(missing.Missing) != 1 || missing.Missing[0] != "anything" {
		t.Errorf("Missing = %v", missing.Missing)
	}
	if len(missing.Available) != 0 {
		t.Errorf("Available = %v, want empty", missing.Available)
	}
}

// The CLI resolves names first, so that a missing one fails the command before
// any confirmation is asked — and, above all, before anything is deleted.
func TestResolveEntriesIsAllOrNothing(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "reviewer.md"), "---\nname: reviewer\n---\n")

	targets, err := ResolveEntries(dir, KindAgent, []string{"reviewer", "ghost"})
	if err == nil {
		t.Fatal("expected an error for a missing name")
	}
	if targets != nil {
		t.Errorf("targets = %+v, want none alongside the error", targets)
	}
	var missing *EntriesNotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("error = %T (%v), want *EntriesNotFoundError", err, err)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "reviewer.md")); err != nil {
		t.Errorf("a failed resolution removed the matched name: %v", err)
	}
}

// Two entries can share a frontmatter name — the picker then offers one row per
// path, and deleting from that selection must take exactly the chosen entry,
// not every namesake the name alone would match.
func TestRemoveEntriesDeletesExactlyTheGivenEntries(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "one.md"), "---\nname: dup\n---\n")
	writeFile(t, filepath.Join(dir, AgentDir, "two.md"), "---\nname: dup\n---\n")

	entries, err := List(dir, KindAgent)
	if err != nil {
		t.Fatal(err)
	}
	// "ocp new" wrote backend.md; only the two namesakes matter here.
	var dupes []Entry
	for _, e := range entries {
		if e.Name == "dup" {
			dupes = append(dupes, e)
		}
	}
	if len(dupes) != 2 {
		t.Fatalf("dupes = %+v, want 2", dupes)
	}

	removed, err := RemoveEntries(dupes[:1])
	if err != nil || len(removed) != 1 || removed[0] != dupes[0].Path {
		t.Fatalf("RemoveEntries = %v, %v", removed, err)
	}
	if _, err := os.Stat(dupes[0].Path); !os.IsNotExist(err) {
		t.Error("the chosen entry was not removed")
	}
	if _, err := os.Stat(dupes[1].Path); err != nil {
		t.Errorf("its namesake was removed too: %v", err)
	}
}

func TestClear(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, AgentDir, "reviewer.md"), "---\nname: reviewer\n---\n")
	writeFile(t, filepath.Join(dir, SkillsDir, "deploy", SkillFile), "---\nname: deploy\n---\n")
	writeFile(t, filepath.Join(dir, CommandDir, "commit.md"), "---\nname: commit\n---\n")
	writeFile(t, filepath.Join(dir, PluginDir, "hooks.ts"), "export default {}\n")

	// Skills only.
	removed, err := Clear(dir, KindSkill)
	if err != nil || len(removed) != 1 {
		t.Fatalf("Clear(skills) = %v, %v", removed, err)
	}
	if agents, _ := List(dir, KindAgent); len(agents) != 2 {
		t.Errorf("Clear(skills) touched the agents: %+v", agents)
	}

	// Everything.
	removed, err = Clear(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 4 { // backend.md, reviewer.md, commit.md, hooks.ts
		t.Errorf("Clear() removed %d items, want 4: %v", len(removed), removed)
	}
	for _, k := range AllKinds {
		if entries, _ := List(dir, k); len(entries) != 0 {
			t.Errorf("%s still has items: %+v", k, entries)
		}
	}
	// The profile and the opencode.json are still standing.
	if !s.Exists("backend") {
		t.Error("Clear deleted the profile")
	}
	if _, err := os.Stat(filepath.Join(dir, ConfigFile)); err != nil {
		t.Errorf("Clear deleted the opencode.json: %v", err)
	}
}

func TestDeleteProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}
	// Simulates an already built shadow HOME.
	shadow := s.HomePath("backend")
	writeFile(t, filepath.Join(shadow, ".config", "marker"), "x")

	dir, err := s.Delete("backend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("the profile directory was not removed")
	}
	if _, err := os.Stat(shadow); !os.IsNotExist(err) {
		t.Error("the shadow HOME was not removed along with it")
	}
	if current, _ := s.Current(); current != "" {
		t.Errorf("current = %q, should have been cleared", current)
	}
	if names, _ := s.List(); strings.Join(names, ",") != "frontend" {
		t.Errorf("profiles = %v", names)
	}
}

func TestDeleteMissingProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	_, err := s.Delete("ghost")
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("error = %T (%v), want *NotFoundError", err, err)
	}
	if !s.Exists("backend") {
		t.Error("a failed Delete must not remove another profile")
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
		t.Errorf("current = %q, want backend", current)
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
		t.Errorf("List = %v, the shadow HOMEs directory must not show up", names)
	}
}

func TestImportCopiesConfigWithoutNodeModules(t *testing.T) {
	s := newTestStore(t)
	src := filepath.Join(t.TempDir(), "opencode")
	writeFile(t, filepath.Join(src, ConfigFile), `{"plugin":["superpowers"]}`)
	writeFile(t, filepath.Join(src, "agents", "commit.md"), "---\nname: commit\ndescription: Commits\n---\n")
	writeFile(t, filepath.Join(src, "skills", "graphify", SkillFile), "---\nname: graphify\n---\n")
	writeFile(t, filepath.Join(src, "plugins", "rtk.ts"), "export default {}\n")
	writeFile(t, filepath.Join(src, "node_modules", "heavy", "index.js"), "// 6MB")
	writeFile(t, filepath.Join(src, "package.json"), `{"dependencies":{}}`)

	dir, skipped, err := s.Import("lab", src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(skipped, ",") != "node_modules" {
		t.Errorf("skipped = %v, want node_modules", skipped)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules")); !os.IsNotExist(err) {
		t.Error("node_modules was copied")
	}

	if got := readFile(t, filepath.Join(dir, ConfigFile)); !strings.Contains(got, "superpowers") {
		t.Errorf("opencode.json = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Errorf("package.json not copied: %v", err)
	}

	agents, _ := List(dir, KindAgent)
	if len(agents) != 1 || agents[0].Name != "commit" {
		t.Errorf("imported agents = %+v", agents)
	}
	skills, _ := List(dir, KindSkill)
	if len(skills) != 1 || skills[0].Name != "graphify" {
		t.Errorf("imported skills = %+v", skills)
	}
	plugins, _ := List(dir, KindPlugin)
	if len(plugins) != 1 || plugins[0].Name != "rtk" {
		t.Errorf("imported plugins = %+v", plugins)
	}

	// Each kind has a directory to write into later — but only one. The source
	// came in the plural form, so the singular one is not created alongside it.
	for _, k := range AllKinds {
		if !hasKindDir(dir, k) {
			t.Errorf("no directory for %s after the import", k)
		}
	}
	for _, sub := range []string{AgentDir, PluginDir} {
		if _, err := os.Stat(filepath.Join(dir, sub)); !os.IsNotExist(err) {
			t.Errorf("%s was created alongside the imported plural form", sub)
		}
	}
	// commands/ did not come from the source, so the default is created.
	if info, err := os.Stat(filepath.Join(dir, CommandDir)); err != nil || !info.IsDir() {
		t.Errorf("directory %s missing after the import", CommandDir)
	}
}

func TestImportErrors(t *testing.T) {
	s := newTestStore(t)
	src := filepath.Join(t.TempDir(), "opencode")
	writeFile(t, filepath.Join(src, ConfigFile), "{}")

	if _, _, err := s.Import("lab", filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Error("importing a missing source should fail")
	}
	if _, _, err := s.Import("a/b", src); err == nil {
		t.Error("importing with an invalid name should fail")
	}

	if _, _, err := s.Import("lab", src); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.Import("lab", src)
	var exists *ExistsError
	if !errors.As(err, &exists) {
		t.Errorf("error = %T (%v), want *ExistsError", err, err)
	}
}

func TestImportRejectsOverlappingPaths(t *testing.T) {
	s := newTestStore(t)
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	// Importing the profiles root itself would create a copy inside itself.
	if _, _, err := s.Import("copy", s.Root); err == nil {
		t.Error("importing overlapping paths should fail")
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
		t.Errorf("DefaultConfigDir = %q, want %q", got, want)
	}
}
