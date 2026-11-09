package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// chdir enters dir and goes back to the original directory at the end of the
// test.
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

// writeSkillInAgents creates a skill in <profile>/.agents/skills, the way
// "npx skills add -g" would running under the shadow HOME.
func writeSkillInAgents(t *testing.T, profileDir, name string) {
	t.Helper()
	write(t, filepath.Join(profileDir, profile.AgentsSkillsDir, name, profile.SkillFile),
		"---\nname: "+name+"\ndescription: test skill\n---\n\nbody\n")
}

func TestBindPicksTheProfileWithoutArguments(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")
	// The last used is frontend: the binding has to beat that.
	h.mustRun("open", "frontend")

	project := t.TempDir()
	chdir(t, project)
	h.mustRun("bind", "backend")

	h.launcher.called = false
	h.mustRun()

	if !h.launcher.called {
		t.Fatal("the binding should open the profile directly, with no menu")
	}
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != h.store.Path("backend") {
		t.Errorf("opened profile = %s, want backend", target)
	}
}

func TestBindAppliesInASubdirectory(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	project := t.TempDir()
	chdir(t, project)
	h.mustRun("bind", "backend")

	sub := filepath.Join(project, "src", "api")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, sub)

	out := h.mustRun("bind")
	if !strings.Contains(out, "backend") {
		t.Errorf("bind = %q, want it to find the root's binding", out)
	}
}

func TestBindRejectsMissingProfile(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())

	out, err := h.run("bind", "ghost")
	if err == nil {
		t.Fatalf("want an error when binding to a profile that does not exist\n%s", out)
	}
}

func TestBindWithoutBinding(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())

	out := h.mustRun("bind")
	if !strings.Contains(out, "no binding") {
		t.Errorf("bind = %q", out)
	}
}

func TestBindRemove(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	project := t.TempDir()
	chdir(t, project)
	h.mustRun("bind", "backend")

	out := h.mustRun("bind", "--rm")
	if !strings.Contains(out, "removed") {
		t.Errorf("bind --rm = %q", out)
	}
	if _, err := os.Stat(filepath.Join(project, profile.BindFile)); err == nil {
		t.Error("the binding file is still on disk")
	}
}

func TestBrokenBindingDoesNotOpenTheMenu(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	project := t.TempDir()
	chdir(t, project)
	h.mustRun("bind", "backend")

	// The profile disappears from outside, as in an "ocp rm" done in another
	// tab.
	if _, err := h.store.Delete("backend"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run()
	if err == nil {
		t.Fatalf("want an explicit error, not the interactive menu\n%s", out)
	}
	if !strings.Contains(err.Error(), "backend") {
		t.Errorf("error = %v, want it to name the bound profile", err)
	}
}

func TestEnvOCPProfilePicksTheProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	chdir(t, t.TempDir())
	t.Setenv(profile.EnvSelect, "backend")

	h.mustRun()

	if !h.launcher.called {
		t.Fatal("OCP_PROFILE should open the profile with no menu")
	}
}

func TestDoctorFailsOnBrokenBinding(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	project := t.TempDir()
	chdir(t, project)
	h.mustRun("bind", "backend")
	if _, err := h.store.Delete("backend"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err == nil {
		t.Fatalf("a binding pointing at nothing is an error\n%s", out)
	}
}
