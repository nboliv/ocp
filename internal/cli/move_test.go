package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

func TestMoveCommand(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("mv", "backend", "api")
	if !strings.Contains(out, "api") {
		t.Errorf("mv = %q", out)
	}
	if h.store.Exists("backend") || !h.store.Exists("api") {
		t.Error("the profile was not renamed")
	}
	if !strings.Contains(h.mustRun("list"), "api") {
		t.Error("the renamed profile does not show up in list")
	}
}

func TestMoveCommandRejectsExistingDestination(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	if out, err := h.run("mv", "backend", "frontend"); err == nil {
		t.Fatalf("want an error when renaming over an existing profile\n%s", out)
	}
}

func TestMoveCommandRejectsInvalidName(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out, err := h.run("mv", "backend", "../escape"); err == nil {
		t.Fatalf("want an error: the name would escape the profiles root\n%s", out)
	}
}

func TestMoveKeepsTheProfileOpenable(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("mv", "backend", "api")

	h.mustRun("open", "api")
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != h.store.Path("api") {
		t.Errorf("opened profile = %s, want api", target)
	}
}

func TestRemoveDryRunDeletesNothing(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("rm", "backend", "--dry-run")
	if !strings.Contains(out, "nothing was deleted") {
		t.Errorf("rm --dry-run = %q", out)
	}
	if !h.store.Exists("backend") {
		t.Fatal("--dry-run deleted the profile")
	}
}

func TestClearDryRunDeletesNothing(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	dir := h.store.Path("backend")
	write(t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\n---\n")

	out := h.mustRun("clear", "backend", "--dry-run")
	if !strings.Contains(out, "nothing was deleted") {
		t.Errorf("clear --dry-run = %q", out)
	}
	entries, err := profile.List(dir, profile.KindSkill)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("skills = %d, want 1: --dry-run must not delete", len(entries))
	}
}

func TestPerProfileBinaryBeatsTheDefault(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := h.store.SetBin("backend", "/bin/ls"); err != nil {
		t.Fatal(err)
	}

	h.mustRun("open", "backend")
	if h.launcher.bin != "/bin/ls" {
		t.Errorf("bin = %q, want the binary pinned by the profile", h.launcher.bin)
	}

	// And a profile with no marker stays on the environment's default binary.
	h.mustRun("new", "frontend")
	h.mustRun("open", "frontend")
	if h.launcher.bin != "/bin/echo" {
		t.Errorf("bin = %q, want /bin/echo", h.launcher.bin)
	}
}

func TestMissingPerProfileBinaryFails(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := h.store.SetBin("backend", "/does/not/exist/opencode"); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("open", "backend")
	if err == nil {
		t.Fatalf("want an error when the pinned binary is gone\n%s", out)
	}
	if h.launcher.called {
		t.Error("it should not have launched anything")
	}
}
