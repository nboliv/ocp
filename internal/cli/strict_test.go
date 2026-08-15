package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// strictKeys are the variables strict mode has to export. They are the contract
// measured against opencode 1.18.10 — see profile.StrictEnv.
var strictKeys = []string{
	"OPENCODE_DISABLE_EXTERNAL_SKILLS",
	"OPENCODE_DISABLE_PROJECT_CONFIG",
}

func (h *harness) assertStrict(t *testing.T, want bool) {
	t.Helper()
	for _, key := range strictKeys {
		got := h.launcher.envValue(key)
		if want && got != "1" {
			t.Errorf("%s = %q, want \"1\"", key, got)
		}
		if !want && got != "" {
			t.Errorf("%s = %q, want empty", key, got)
		}
	}
}

func TestLaunchWithoutStrictModeSetsNothing(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("backend")
	h.assertStrict(t, false)
}

func TestStrictFlagTurnsItOnAtLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("--strict", "backend")
	h.assertStrict(t, true)
}

func TestStrictMarkerTurnsItOnAtLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")

	if !h.store.Strict("backend") {
		t.Fatal("ocp new --strict did not mark the profile")
	}
	h.mustRun("backend")
	h.assertStrict(t, true)
}

func TestStrictEnvTurnsItOnAtLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv("OCP_STRICT", "1")

	h.mustRun("backend")
	h.assertStrict(t, true)
}

func TestStrictModeAppliesInSharedMode(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")

	// The two are orthogonal: --shared decides where the config comes from,
	// --strict decides what opencode ignores walking up from the cwd.
	h.mustRun("--shared", "backend")
	h.assertStrict(t, true)
	if got := h.launcher.envValue(profile.EnvConfigDir); got == "" {
		t.Error("shared mode should still set OPENCODE_CONFIG_DIR")
	}
}

func TestNewStrictWarnsAboutSkillsInAgents(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	// A skill installed with "npx skills" inside the profile.
	writeSkillInAgents(t, h.store.Path("backend"), "review")

	out := h.mustRun("show", "backend")
	if !strings.Contains(out, "off (opencode still reads") {
		t.Errorf("show without strict = %q", out)
	}

	if err := h.store.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}
	out = h.mustRun("show", "backend")
	if !strings.Contains(out, "will not load") {
		t.Errorf("show with strict = %q, want a warning about .agents/skills", out)
	}
}

// fakeLeakyHome points $HOME at a directory with a .claude inside and enters
// it: it is the scenario where opencode treats the home as the project root.
func fakeLeakyHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude", "skills", "x", "SKILL.md"), "---\nname: x\n---\n")
	t.Setenv("HOME", home)

	chdir(t, home)
	// On macOS TempDir comes under /var, a link to /private/var; CheckCwd
	// compares strings, so $HOME has to be the already resolved path.
	real, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", real)
}

func TestDoctorDoesNotWarnAboutTheCwdWhenTheProfileIsStrict(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "strict", "--strict")
	h.mustRun("strict")
	fakeLeakyHome(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if strings.Contains(out, "breaking the isolation") {
		t.Errorf("doctor = %q, want silence: strict mode already closes that gap", out)
	}
}

func TestDoctorWarnsAboutTheCwdWhenTheProfileIsNotStrict(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "normal")
	h.mustRun("normal")
	fakeLeakyHome(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if !strings.Contains(out, "breaking the isolation") {
		t.Errorf("doctor = %q, want the leak warning", out)
	}
}

func TestDoctorWarnsAboutTheCostOfStrictMode(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")
	writeSkillInAgents(t, h.store.Path("backend"), "review")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor: %v\n%s", err, out)
	}
	if !strings.Contains(out, ".agents/skills") || !strings.Contains(out, "review") {
		t.Errorf("doctor = %q, want a warning that the skill will not load", out)
	}
}
