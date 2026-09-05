package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/xdg"
)

// fakeHome builds a stand-in for a real home, with the entries that matter.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".gitconfig"), "[user]\n")
	mustWrite(t, filepath.Join(home, ".ssh", "id_ed25519"), "key")
	mustWrite(t, filepath.Join(home, ".config", "gh", "hosts.yml"), "github.com:\n")
	mustWrite(t, filepath.Join(home, ".config", "opencode", "opencode.json"), `{"plugin":["global"]}`)
	mustWrite(t, filepath.Join(home, ".config", "opencode", "agent", "global.md"), "---\nname: global\n---\n")
	mustWrite(t, filepath.Join(home, ".opencode", "agent", "home.md"), "---\nname: home\n---\n")
	mustWrite(t, filepath.Join(home, ".claude", "skills", "x", "SKILL.md"), "---\nname: x\n---\n")
	// Where "npx skills add -g" installs.
	mustWrite(t, filepath.Join(home, ".agents", "skills", "grill-me", "SKILL.md"), "---\nname: grill-me\n---\n")
	return home
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildIsolatesOpencodeRoots(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")

	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	// The global configuration roots must not exist in the shadow. Two of them
	// are rebuilt pointing at the profile and have tests of their own.
	rebuilt := map[string]bool{".config": true, AgentsDir: true}
	for _, name := range Isolated {
		if rebuilt[name] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(h.Dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s should be absent from the shadow HOME", name)
		}
	}

	// .config/opencode points at the profile, not at the global one.
	target, err := os.Readlink(filepath.Join(h.ConfigDir, "opencode"))
	if err != nil {
		t.Fatalf("link .config/opencode: %v", err)
	}
	if target != prof {
		t.Errorf(".config/opencode -> %q, want %q", target, prof)
	}
	if _, err := os.Stat(filepath.Join(h.ConfigDir, "opencode", "agent", "global.md")); !os.IsNotExist(err) {
		t.Error("the global agent leaked into the profile")
	}
}

// ~/.agents is where "npx skills -g" installs and OpenCode reads as
// ~/.agents/**/SKILL.md. Inside the sandbox it has to be the profile's own.
func TestBuildPointsAgentsAtTheProfile(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")

	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(prof, AgentsDir)
	target, err := os.Readlink(filepath.Join(h.Dir, AgentsDir))
	if err != nil {
		t.Fatalf("link .agents: %v", err)
	}
	if target != want {
		t.Errorf(".agents -> %q, want %q", target, want)
	}
	if h.AgentsDir != want {
		t.Errorf("Home.AgentsDir = %q, want %q", h.AgentsDir, want)
	}
	// The target exists: a broken link would make the installer fail.
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("%s is not a directory: %v", want, err)
	}
	// And the global skills are not visible through it.
	leak := filepath.Join(h.Dir, AgentsDir, "skills", "grill-me", "SKILL.md")
	if _, err := os.Stat(leak); !os.IsNotExist(err) {
		t.Error("the ~/.agents skills leaked into the profile")
	}
}

// Rebuilding must neither pile up junk nor break the links that are already
// correct.
func TestBuildRebuildIsIdempotent(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")
	dir := filepath.Join(t.TempDir(), "shadow")

	first, err := Build(dir, home, prof)
	if err != nil {
		t.Fatal(err)
	}
	// A skill installed by the profile survives the rebuild.
	mustWrite(t, filepath.Join(first.AgentsDir, "skills", "tdd", "SKILL.md"), "---\nname: tdd\n---\n")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatalf("second build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentsDir, "skills", "tdd", "SKILL.md")); err != nil {
		t.Errorf("the profile skill vanished on rebuild: %v", err)
	}
}

func TestBuildMirrorsEverythingElse(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()

	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	// git and ssh have to keep working inside the sandbox.
	for _, rel := range []string{".gitconfig", ".ssh/id_ed25519", ".config/gh/hosts.yml"} {
		path := filepath.Join(h.Dir, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s not reachable in the shadow: %v", rel, err)
		}
	}
}

func TestBuildIsIdempotentAndPrunes(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	dir := filepath.Join(t.TempDir(), "shadow")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	// A new entry in the real home shows up; a removed one disappears.
	mustWrite(t, filepath.Join(home, ".netrc"), "machine x")
	if err := os.Remove(filepath.Join(home, ".gitconfig")); err != nil {
		t.Fatal(err)
	}

	h, err := Build(dir, home, prof)
	if err != nil {
		t.Fatalf("second Build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.Dir, ".netrc")); err != nil {
		t.Errorf("the new .netrc was not mirrored: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, ".gitconfig")); !os.IsNotExist(err) {
		t.Error("the stale .gitconfig link was not pruned")
	}
}

func TestBuildFollowsProfileChange(t *testing.T) {
	home := fakeHome(t)
	dir := filepath.Join(t.TempDir(), "shadow")
	first := t.TempDir()
	second := t.TempDir()

	if _, err := Build(dir, home, first); err != nil {
		t.Fatal(err)
	}
	h, err := Build(dir, home, second)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(filepath.Join(h.ConfigDir, "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != second {
		t.Errorf(".config/opencode -> %q, want %q", target, second)
	}
}

func TestBuildNeverTouchesRealHome(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	dir := filepath.Join(t.TempDir(), "shadow")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	// Aggressive pruning: a second Build must not delete anything from the real
	// home.
	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		".gitconfig", ".ssh/id_ed25519",
		".config/opencode/opencode.json", ".opencode/agent/home.md", ".claude/skills/x/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(rel))); err != nil {
			t.Errorf("the real home lost %s: %v", rel, err)
		}
	}
}

func TestBuildRejectsRealHome(t *testing.T) {
	home := fakeHome(t)
	if _, err := Build(home, home, t.TempDir()); err == nil {
		t.Fatal("Build on the home itself should fail")
	}
}

// The shadow lives inside ~/.config/opencode-profiles/.homes; linking
// opencode-profiles back into the shadow makes the shadow contain itself — an
// infinite symlink cycle. It crashed VSCode's renderer with OOM whenever
// ~/.config or the home was watched, because the traversal never ends.
func TestBuildDoesNotLinkItsOwnAncestor(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	dir := filepath.Join(home, ".config", "opencode-profiles", ".homes", "backend")

	h, err := Build(dir, home, prof)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(h.ConfigDir, "opencode-profiles")); !os.IsNotExist(err) {
		t.Fatal(".config/opencode-profiles linked into the shadow: infinite symlink cycle")
	}
	// The rest of ~/.config is still mirrored.
	if _, err := os.Stat(filepath.Join(h.Dir, ".config", "gh", "hosts.yml")); err != nil {
		t.Errorf(".config/gh not mirrored: %v", err)
	}

	// A stale cycle link from a build made before this fix must be pruned.
	stale := filepath.Join(h.ConfigDir, "opencode-profiles")
	if err := os.Symlink(filepath.Join(home, ".config", "opencode-profiles"), stale); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Error("the stale ancestor link was not pruned on rebuild")
	}
}

func TestEnvKeepsDataDirsShared(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	env := h.Env([]string{"PATH=/bin", "HOME=" + home}, home, "")
	get := func(key string) string { return xdg.Lookup(env, key) }

	if got := get("HOME"); got != h.Dir {
		t.Errorf("HOME = %q, want %q", got, h.Dir)
	}
	if got := get("XDG_CONFIG_HOME"); got != h.ConfigDir {
		t.Errorf("XDG_CONFIG_HOME = %q, want %q", got, h.ConfigDir)
	}
	// Auth, sessions and database stay shared with the real home.
	for key, want := range map[string]string{
		"XDG_DATA_HOME":  filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME": filepath.Join(home, ".cache"),
		"XDG_STATE_HOME": filepath.Join(home, ".local", "state"),
	} {
		if got := get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if strings.Count(strings.Join(env, " "), "HOME=") == 0 {
		t.Error("HOME vanished from the environment")
	}
	if got := get("PATH"); got != "/bin" {
		t.Errorf("PATH = %q, should be preserved", got)
	}
}

func TestEnvRespectsExistingXDG(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := h.Env([]string{"XDG_DATA_HOME=/data/mine"}, home, "")
	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != "/data/mine" {
		t.Errorf("XDG_DATA_HOME = %q, want the user's value preserved", got)
	}
}

// A profile with isolated data has credentials, sessions and a database of its
// own.
func TestEnvIsolatesDataWhenAsked(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "data", "backend")

	env := h.Env([]string{"PATH=/bin"}, home, data)

	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != data {
		t.Errorf("XDG_DATA_HOME = %q, want %q", got, data)
	}
	// Cache and state stay shared: what separates accounts is the data root.
	if got, want := xdg.Lookup(env, "XDG_CACHE_HOME"), filepath.Join(home, ".cache"); got != want {
		t.Errorf("XDG_CACHE_HOME = %q, want %q", got, want)
	}
}

// Inheriting XDG_DATA_HOME from the environment would send the profile right
// back to the data it is supposed to be leaving behind.
func TestEnvDataIsolationBeatsTheEnvironment(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(t.TempDir(), "data", "backend")

	env := h.Env([]string{"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share")}, home, data)
	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != data {
		t.Errorf("XDG_DATA_HOME = %q, want %q", got, data)
	}
	if strings.Count(strings.Join(env, " "), "XDG_DATA_HOME=") != 1 {
		t.Errorf("duplicate XDG_DATA_HOME in the environment: %v", env)
	}
}

func TestEnvOverridesInheritedConfigHome(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "shadow"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// An inherited XDG_CONFIG_HOME pointing at the real one would destroy the
	// isolation.
	env := h.Env([]string{"XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}, home, "")
	if got := xdg.Lookup(env, "XDG_CONFIG_HOME"); got != h.ConfigDir {
		t.Errorf("XDG_CONFIG_HOME = %q, want %q", got, h.ConfigDir)
	}
}
