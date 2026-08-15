package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// leakyHome builds a real home with the folders OpenCode finds through the cwd.
func leakyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "skills", "graphify", "SKILL.md"), "---\nname: graphify\n---\n")
	mustWrite(t, filepath.Join(home, ".opencode", "skill", "task", "SKILL.md"), "---\nname: task\n---\n")
	return home
}

func mustMkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckCwdDetectsHomeAsProject(t *testing.T) {
	home := leakyHome(t)

	leak := CheckCwd(home, home)
	if leak == nil {
		t.Fatal("CheckCwd = nil, want a leak: the cwd is the home itself")
	}
	if strings.Join(leak.Dirs, ",") != ".claude,.opencode" {
		t.Errorf("Dirs = %v, want .claude and .opencode (no .agents, which does not exist)", leak.Dirs)
	}
	if w := leak.Warning(); !strings.Contains(w, "~/.claude") || !strings.HasSuffix(w, "\n") {
		t.Errorf("Warning = %q", w)
	}
}

func TestCheckCwdWalkingUpToTheHome(t *testing.T) {
	home := leakyHome(t)
	dir := mustMkdir(t, filepath.Join(home, "projects", "no-git"))

	leak := CheckCwd(dir, home)
	if leak == nil {
		t.Fatal("CheckCwd = nil, want a leak: nothing stops the walk up to the home")
	}
	if leak.Cwd != dir || leak.Home != home {
		t.Errorf("leak = %+v", leak)
	}
}

func TestCheckCwdStopsAtTheRepoRoot(t *testing.T) {
	home := leakyHome(t)
	repo := mustMkdir(t, filepath.Join(home, "projects", "app"))
	mustMkdir(t, filepath.Join(repo, ".git"))
	sub := mustMkdir(t, filepath.Join(repo, "internal", "api"))

	for _, dir := range []string{repo, sub} {
		if leak := CheckCwd(dir, home); leak != nil {
			t.Errorf("CheckCwd(%s) = %+v, want nil: the .git stops the walk", dir, leak)
		}
	}
}

// In worktrees and submodules .git is a file, not a directory.
func TestCheckCwdAcceptsGitAsAFile(t *testing.T) {
	home := leakyHome(t)
	repo := mustMkdir(t, filepath.Join(home, "worktree"))
	mustWrite(t, filepath.Join(repo, ".git"), "gitdir: /somewhere/else\n")

	if leak := CheckCwd(repo, home); leak != nil {
		t.Errorf("CheckCwd = %+v, want nil", leak)
	}
}

func TestCheckCwdOutsideTheHome(t *testing.T) {
	home := leakyHome(t)
	outside := mustMkdir(t, filepath.Join(t.TempDir(), "work"))

	if leak := CheckCwd(outside, home); leak != nil {
		t.Errorf("CheckCwd = %+v, want nil: the cwd is outside the home", leak)
	}
}

// With none of the LeakSources folders there is nothing to leak, even opening
// opencode inside the home.
func TestCheckCwdHomeWithoutAgentConfig(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".gitconfig"), "[user]\n")

	if leak := CheckCwd(home, home); leak != nil {
		t.Errorf("CheckCwd = %+v, want nil", leak)
	}
}

// A lone .opencode/ does not stop the search — only .git does.
func TestCheckCwdIgnoresOpencodeAsAMarker(t *testing.T) {
	home := leakyHome(t)
	dir := mustMkdir(t, filepath.Join(home, "project"))
	mustMkdir(t, filepath.Join(dir, ".opencode"))

	if leak := CheckCwd(dir, home); leak == nil {
		t.Error("CheckCwd = nil, want a leak: .opencode is not a project root")
	}
}
