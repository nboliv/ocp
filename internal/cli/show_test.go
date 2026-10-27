package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

func TestShowSharingProfile(t *testing.T) {
	real := fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend")

	out := h.mustRun("show", "backend")

	for _, want := range []string{
		"backend",
		h.store.Path("backend"),
		"shared with the real home",
		real,
		"default agent",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("show = %q, missing %q", out, want)
		}
	}
	// The counts of each kind show up.
	for _, label := range []string{"agents", "skills", "commands", "plugins"} {
		if !strings.Contains(out, label) {
			t.Errorf("show = %q, missing the %s line", out, label)
		}
	}
}

func TestShowCountsTheItems(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend") // 1 reviewer + 1 agent from new, 1 skill, 1 command, 1 plugin

	out := h.mustRun("show", "backend")
	for _, want := range []string{"agents  2", "skills  1", "commands  1", "plugins  1"} {
		// tabwriter aligns with at least two spaces.
		if !strings.Contains(normalize(out), normalize(want)) {
			t.Errorf("show = %q, missing %q", out, want)
		}
	}
}

func TestShowIsolatedProfile(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")

	out := h.mustRun("show", "work")
	if !strings.Contains(out, "isolated in "+h.store.DataPath("work")) {
		t.Errorf("show = %q", out)
	}
	if !strings.Contains(out, "none — authenticate") {
		t.Errorf("show should warn that a credential is missing: %q", out)
	}

	write(t, filepath.Join(h.store.DataPath("work"), "opencode", "auth.json"), "{}")
	out = h.mustRun("show", "work")
	if !strings.Contains(out, "auth.json") {
		t.Errorf("show should list the credential: %q", out)
	}
}

func TestShowV2Caveat(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "next", "--engine", profile.EngineV2)

	out := h.mustRun("show", "next")
	for _, want := range []string{"engine v2", "private state", "sessions and database follow the data setting"} {
		if !strings.Contains(normalize(out), want) {
			t.Errorf("show = %q, missing %q", out, want)
		}
	}
}

func TestShowMarksTheCurrentProfile(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out := h.mustRun("show", "backend"); strings.Contains(out, "current profile") {
		t.Errorf("no profile has been used yet: %q", out)
	}
	h.mustRun("open", "backend")
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "current profile") {
		t.Errorf("show = %q", out)
	}
}

func TestShowDefaultAgent(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	// "new" already writes default_agent.
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "default agent") {
		t.Errorf("show = %q", out)
	}

	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), `{}`)
	if out := h.mustRun("show", "backend"); !strings.Contains(out, "(not set)") {
		t.Errorf("show without default_agent = %q", out)
	}
}

func TestShowRejectsInvalidJSON(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{broken")

	if _, err := h.run("show", "backend"); err == nil {
		t.Fatal("expected an invalid-JSON error")
	}
}

// normalize collapses whitespace so the tests do not depend on tabwriter's
// alignment.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
