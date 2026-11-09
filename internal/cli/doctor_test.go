package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// With the environment coming from checkCtx, each check runs on its own: the
// working directory and the home can be described instead of changed on the
// test process, which is global and does not survive parallel tests.
func TestChecksRunInIsolation(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	t.Run("a cwd inside the home with no repository leaks", func(t *testing.T) {
		home := t.TempDir()
		// opencode would walk up from here to the home and treat it as the
		// project.
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		inside := filepath.Join(home, "no-repo")
		if err := os.MkdirAll(inside, 0o755); err != nil {
			t.Fatal(err)
		}

		r := &report{}
		checkCwd(&checkCtx{Store: h.store, Cwd: inside, RealHome: home}, r)
		if r.warns != 1 {
			t.Fatalf("warnings = %d, want 1: %+v", r.warns, r.checks)
		}
		if !strings.Contains(r.checks[0].Message, "project root") {
			t.Errorf("warning = %q", r.checks[0].Message)
		}
	})

	t.Run("a cwd outside the home does not leak", func(t *testing.T) {
		r := &report{}
		checkCwd(&checkCtx{Store: h.store, Cwd: t.TempDir(), RealHome: t.TempDir()}, r)
		if r.warns != 0 || r.fails != 0 {
			t.Errorf("the check complained about a cwd outside the home: %+v", r.checks)
		}
	})

	t.Run("without a cwd the check does not run", func(t *testing.T) {
		r := &report{}
		checkCwd(&checkCtx{Store: h.store}, r)
		if len(r.checks) != 0 {
			t.Errorf("the check had an opinion without knowing where it is: %+v", r.checks)
		}
	})

	t.Run("checkRoot publishes the profiles for the following checks", func(t *testing.T) {
		c := &checkCtx{Store: h.store}
		checkRoot(c, &report{})
		if len(c.Names) != 1 || c.Names[0] != "backend" {
			t.Errorf("Names = %v", c.Names)
		}
	})
}

func TestDoctorHealthyInstall(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.seed("backend")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("doctor failed a healthy install: %v\n%s", err, out)
	}
	if strings.Contains(out, "[error") {
		t.Errorf("doctor = %q", out)
	}
	for _, want := range []string{"opencode at ", "1 profile in ", "backend", "shared data"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor = %q, missing %q", out, want)
		}
	}
}

func TestDoctorWithoutProfiles(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("having no profiles is not an error: %v", err)
	}
	if !strings.Contains(out, "[warn") || !strings.Contains(out, "ocp new") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorWithoutTheBinary(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv(launch.EnvBin, "/does/not/exist/opencode")

	out, err := h.run("doctor")
	if err == nil {
		t.Fatal("doctor should fail without the binary")
	}
	if !strings.Contains(out, "[error") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(err.Error(), "1 error") {
		t.Errorf("summary = %q", err.Error())
	}
}

func TestDoctorChecksOpenCodeVersion(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	bin := filepath.Join(t.TempDir(), "opencode")
	writeExecutable(t, bin, "#!/bin/sh\nprintf 'opencode 2.0.0\\n'\n")
	t.Setenv(launch.EnvBin, bin)

	out, err := h.run("doctor", "--json")
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"level": "warn"`) || !strings.Contains(out, "newer than the last verified") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorWarnsWhenOpenCodeVersionCannotBeDetermined(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	bin := filepath.Join(t.TempDir(), "opencode")
	writeExecutable(t, bin, "#!/bin/sh\nexit 1\n")
	t.Setenv(launch.EnvBin, bin)

	out, err := h.run("doctor", "--json")
	if err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "could not determine the opencode version") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorReportsEngineBinaryMismatch(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend", "--engine", profile.EngineV2)
	bin := filepath.Join(t.TempDir(), "opencode")
	writeExecutable(t, bin, "#!/bin/sh\nprintf 'opencode 1.18.10\\n'\n")
	t.Setenv(launch.EnvBin, bin)

	out := h.mustRun("doctor")
	if !strings.Contains(out, "profile engine v2 does not match binary v1") {
		t.Errorf("doctor = %q, want an engine/binary mismatch warning", out)
	}
	if !strings.Contains(out, "V2 sessions and database remain shared") {
		t.Errorf("doctor = %q, want the shared-data caveat", out)
	}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorDetectsInvalidJSON(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{broken")

	out, err := h.run("doctor")
	if err == nil {
		t.Fatal("doctor should fail with an invalid opencode.json")
	}
	if !strings.Contains(out, "[error") || !strings.Contains(out, "backend") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorWarnsAboutProfileWithoutConfig(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	if err := os.Remove(filepath.Join(h.store.Path("backend"), profile.ConfigFile)); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("a profile without opencode.json is a warning, not an error: %v", err)
	}
	if !strings.Contains(out, "no "+profile.ConfigFile) {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorWarnsAboutIsolatedDataWithoutCredentials(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("missing credentials are a warning, not an error: %v", err)
	}
	if !strings.Contains(out, "still without credentials") {
		t.Errorf("doctor = %q", out)
	}

	// With a credential the warning goes away.
	write(t, filepath.Join(h.store.DataPath("work"), "opencode", "auth.json"), "{}")
	out = h.mustRun("doctor")
	if strings.Contains(out, "still without credentials") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(out, "data isolated in") {
		t.Errorf("doctor = %q", out)
	}
}

func TestDoctorDetectsOrphans(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")
	h.mustRun("new", "backend")
	data := h.store.DataPath("work")

	// An "rm -rf" on the profile, outside ocp.
	if err := os.RemoveAll(h.store.Path("work")); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("an orphan is a warning, not an error: %v", err)
	}
	if !strings.Contains(out, data) || !strings.Contains(out, "no longer exist") {
		t.Errorf("doctor = %q", out)
	}
	if !strings.Contains(out, "credentials") {
		t.Errorf("doctor should explain why the orphan matters: %q", out)
	}
}

func TestDoctorWarnsAboutMissingCurrentProfile(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("open", "backend")
	if err := os.RemoveAll(h.store.Path("backend")); err != nil {
		t.Fatal(err)
	}

	out, err := h.run("doctor")
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if !strings.Contains(out, "no longer exists") {
		t.Errorf("doctor = %q", out)
	}
}
