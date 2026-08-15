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
		t.Errorf("Create returned %q, want %q", dir, want)
	}

	for _, sub := range []string{AgentDir, SkillsDir, PluginDir} {
		info, err := os.Stat(filepath.Join(dir, sub))
		if err != nil {
			t.Errorf("subdirectory %s not created: %v", sub, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s is not a directory", sub)
		}
	}

	var cfg map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, ConfigFile))), &cfg); err != nil {
		t.Fatalf("invalid opencode.json: %v", err)
	}
	if cfg["default_agent"] != "backend" {
		t.Errorf(`default_agent = %v, want "backend"`, cfg["default_agent"])
	}

	agentPath := filepath.Join(dir, AgentDir, "backend.md")
	fm := ParseFrontmatter([]byte(readFile(t, agentPath)))
	if got := fm.String("name"); got != "backend" {
		t.Errorf("frontmatter name = %q, want %q", got, "backend")
	}
	if fm.String("description") == "" {
		t.Error("empty frontmatter description in the generated agent")
	}
}

func TestCreateRejectsDuplicateAndInvalidNames(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if _, err := s.Create("backend"); err == nil {
		t.Fatal("a duplicate Create should fail")
	} else {
		var exists *ExistsError
		if !errors.As(err, &exists) {
			t.Errorf("error = %T (%v), want *ExistsError", err, err)
		}
	}

	for _, name := range []string{"", "  ", ".hidden", "a/b", "..", "."} {
		if _, err := s.Create(name); err == nil {
			t.Errorf("Create(%q) should fail", name)
		}
	}
}

func TestListEmptyAndMissingRoot(t *testing.T) {
	s := newTestStore(t)

	// A missing root is not an error.
	names, err := s.List()
	if err != nil {
		t.Fatalf("List with a missing root: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("List = %v, want empty", names)
	}

	// An existing but empty root.
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	names, err = s.List()
	if err != nil {
		t.Fatalf("List with an empty root: %v", err)
	}
	if len(names) != 0 {
		t.Errorf("List = %v, want empty", names)
	}

	if _, err := s.Resolve("backend"); err == nil {
		t.Fatal("Resolve on an empty root should fail")
	}
}

func TestListSortsAndIgnoresNonProfiles(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "frontend")
	mustCreate(t, s, "backend")

	// A loose file and a hidden directory are not profiles.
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
		t.Errorf("List = %q, want %q", got, want)
	}
}

func TestResolveMissingProfileSuggestsAvailable(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	_, err := s.Resolve("backendd")
	if err == nil {
		t.Fatal("resolving a missing profile should fail")
	}
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("error = %T (%v), want *NotFoundError", err, err)
	}
	if got, want := strings.Join(nf.Available, ","), "backend,frontend"; got != want {
		t.Errorf("Available = %q, want %q", got, want)
	}
	for _, want := range []string{`"backendd"`, "backend", "frontend", s.Root} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not contain %q", err.Error(), want)
		}
	}
}

func TestResolveWithNoProfilesSuggestsNew(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Resolve("backend")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "ocp new") {
		t.Errorf("message %q should suggest 'ocp new'", err.Error())
	}
}

func TestCloneCopiesAndRenamesAgent(t *testing.T) {
	s := newTestStore(t)
	src := mustCreate(t, s, "backend")

	// Extra content to check the recursive copy.
	writeFile(t, filepath.Join(src, SkillsDir, "deploy", SkillFile),
		"---\nname: deploy\ndescription: Deploys the app\n---\n\ncontent\n")
	writeFile(t, filepath.Join(src, PluginDir, "hooks.ts"), "export default {}\n")
	writeFile(t, filepath.Join(src, AgentDir, "reviewer.md"),
		"---\nname: reviewer\ndescription: Reviews code\n---\n")

	dstDir, err := s.Clone("backend", "backend-v2")
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if want := s.Path("backend-v2"); dstDir != want {
		t.Errorf("Clone returned %q, want %q", dstDir, want)
	}

	// The main agent was renamed; the others were left intact.
	if _, err := os.Stat(filepath.Join(dstDir, AgentDir, "backend.md")); !os.IsNotExist(err) {
		t.Error("agent/backend.md should have been renamed")
	}
	renamed := filepath.Join(dstDir, AgentDir, "backend-v2.md")
	fm := ParseFrontmatter([]byte(readFile(t, renamed)))
	if got := fm.String("name"); got != "backend-v2" {
		t.Errorf("frontmatter name = %q, want %q", got, "backend-v2")
	}
	if got := fm.String("mode"); got != "primary" {
		t.Errorf("the clone did not preserve the rest of the frontmatter: mode = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstDir, AgentDir, "reviewer.md")); err != nil {
		t.Errorf("the secondary agent was not copied: %v", err)
	}

	// default_agent updated, the rest of opencode.json preserved.
	var cfg map[string]any
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dstDir, ConfigFile))), &cfg); err != nil {
		t.Fatalf("invalid opencode.json after the clone: %v", err)
	}
	if cfg["default_agent"] != "backend-v2" {
		t.Errorf(`default_agent = %v, want "backend-v2"`, cfg["default_agent"])
	}
	if cfg["$schema"] != "https://opencode.ai/config.json" {
		t.Errorf("the clone lost $schema: %v", cfg["$schema"])
	}

	// Skills and plugins copied.
	if got := readFile(t, filepath.Join(dstDir, PluginDir, "hooks.ts")); got != "export default {}\n" {
		t.Errorf("plugin not copied correctly: %q", got)
	}
	skills, err := List(dstDir, KindSkill)
	if err != nil || len(skills) != 1 || skills[0].Name != "deploy" {
		t.Errorf("skills after the clone = %v (err=%v)", skills, err)
	}

	// The source is still intact.
	if _, err := os.Stat(filepath.Join(src, AgentDir, "backend.md")); err != nil {
		t.Errorf("the clone changed the source: %v", err)
	}
}

func TestCloneErrors(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	if _, err := s.Clone("missing", "new"); err == nil {
		t.Error("cloning a missing source should fail")
	} else {
		var nf *NotFoundError
		if !errors.As(err, &nf) {
			t.Errorf("error = %T, want *NotFoundError", err)
		}
	}

	if _, err := s.Clone("backend", "frontend"); err == nil {
		t.Error("cloning over an existing profile should fail")
	}
	if _, err := s.Clone("backend", "a/b"); err == nil {
		t.Error("cloning with an invalid name should fail")
	}
	// An invalid destination must not leave junk behind.
	if names, _ := s.List(); len(names) != 2 {
		t.Errorf("profiles after the failed clones = %v, want 2", names)
	}
}

func TestCloneWithoutMatchingAgentOrConfig(t *testing.T) {
	s := newTestStore(t)
	// A hand-made profile, with no agent/<name>.md and no opencode.json.
	dir := s.Path("loose")
	writeFile(t, filepath.Join(dir, AgentDir, "other.md"), "no frontmatter\n")

	dstDir, err := s.Clone("loose", "copy")
	if err != nil {
		t.Fatalf("Clone should tolerate a profile without a same-named agent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, ConfigFile)); !os.IsNotExist(err) {
		t.Error("the clone should not invent an opencode.json")
	}
	if got := readFile(t, filepath.Join(dstDir, AgentDir, "other.md")); got != "no frontmatter\n" {
		t.Errorf("copied content = %q", got)
	}
}

func TestCloneRejectsInvalidJSON(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, ConfigFile), "{ this is not json")

	if _, err := s.Clone("backend", "backend-v2"); err == nil {
		t.Fatal("cloning with an invalid opencode.json should fail")
	}
	if s.Exists("backend-v2") {
		t.Error("a failed clone should remove the partial destination")
	}
}

func TestCurrentRoundTrip(t *testing.T) {
	s := newTestStore(t)

	name, err := s.Current()
	if err != nil {
		t.Fatalf("Current with no record: %v", err)
	}
	if name != "" {
		t.Errorf("Current = %q, want empty", name)
	}

	if err := s.SetCurrent("backend"); err != nil {
		t.Fatalf("SetCurrent: %v", err)
	}
	if name, err = s.Current(); err != nil || name != "backend" {
		t.Errorf("Current = %q (err=%v), want %q", name, err, "backend")
	}

	// The .current file must not become a profile.
	if names, _ := s.List(); len(names) != 0 {
		t.Errorf("List = %v, want empty (.current must be ignored)", names)
	}
}

func TestDefaultRootUsesEnv(t *testing.T) {
	t.Setenv(EnvProfilesDir, "/tmp/ocp-profiles")
	root, err := DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != "/tmp/ocp-profiles" {
		t.Errorf("DefaultRoot = %q", root)
	}

	t.Setenv(EnvProfilesDir, "")
	root, err = DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".config", "opencode-profiles"); root != want {
		t.Errorf("DefaultRoot = %q, want %q", root, want)
	}

	t.Setenv(EnvProfilesDir, "~/profiles")
	root, err = DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "profiles"); root != want {
		t.Errorf("DefaultRoot with ~ = %q, want %q", root, want)
	}
}
