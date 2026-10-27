package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// fakeDataHome points the process's XDG_DATA_HOME at a test directory and
// returns it. Without that, the data tests would depend on the environment of
// whoever runs them.
func fakeDataHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	return dir
}

func TestDefaultProfileSharesTheData(t *testing.T) {
	real := fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("open", "backend")

	if got := h.launcher.envValue("XDG_DATA_HOME"); got != real {
		t.Errorf("XDG_DATA_HOME = %q, want %q (shared data)", got, real)
	}
	if h.store.DataIsolated("backend") {
		t.Error("a profile created without the flag should not isolate data")
	}
}

func TestNewIsolateDataUsesItsOwnData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	out := h.mustRun("new", "backend", "--isolate-data")

	if !strings.Contains(out, "data isolated") {
		t.Errorf("the output should explain the isolation: %q", out)
	}
	if !strings.Contains(out, "no credentials yet") {
		t.Errorf("the output should warn that authentication is missing: %q", out)
	}

	h.mustRun("open", "backend")
	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("backend"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, want %q", got, want)
	}
	// The directory has to exist before opencode writes into it.
	if info, err := os.Stat(h.store.DataPath("backend")); err != nil || !info.IsDir() {
		t.Errorf("the data directory is missing: %v", err)
	}
}

// Two isolated profiles must not see each other.
func TestIsolatedProfilesDoNotShareData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")
	h.mustRun("new", "personal", "--isolate-data")

	h.mustRun("open", "work")
	work := h.launcher.envValue("XDG_DATA_HOME")
	h.mustRun("open", "personal")
	personal := h.launcher.envValue("XDG_DATA_HOME")

	if work == personal {
		t.Fatalf("both profiles point at %q", work)
	}
}

func TestImportIsolateDataInheritsTheCredentials(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")

	out := h.mustRun("import", "lab", "--from", src, "--isolate-data")
	if !strings.Contains(out, "credentials copied") {
		t.Errorf("the output should mention the credentials: %q", out)
	}

	got := filepath.Join(h.store.DataPath("lab"), "opencode", "auth.json")
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("the credential was not seeded: %v", err)
	}
	if string(data) != `{"token":"real"}` {
		t.Errorf("credential = %s", data)
	}
	// And the real home was not touched.
	if _, err := os.Stat(filepath.Join(real, "opencode", "auth.json")); err != nil {
		t.Errorf("the real home's credential is gone: %v", err)
	}
}

func TestImportWithoutFlagSharesData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")

	h.mustRun("import", "lab", "--from", src)
	if h.store.DataIsolated("lab") {
		t.Error("an import without the flag should not isolate data")
	}
}

func TestCloneInheritsTheDataMode(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")
	write(t, filepath.Join(h.store.DataPath("work"), "opencode", "auth.json"), `{"token":"work"}`)

	out := h.mustRun("clone", "work", "work-v2")
	if !h.store.DataIsolated("work-v2") {
		t.Fatalf("the clone should inherit the isolation: %q", out)
	}
	// The credential comes from the source, not from the real home.
	data, err := os.ReadFile(filepath.Join(h.store.DataPath("work-v2"), "opencode", "auth.json"))
	if err != nil {
		t.Fatalf("the credential was not inherited: %v", err)
	}
	if string(data) != `{"token":"work"}` {
		t.Errorf("credential = %s, want the source's", data)
	}
}

func TestCloneWithShareData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")

	h.mustRun("clone", "work", "open", "--share-data")
	if h.store.DataIsolated("open") {
		t.Error("--share-data should turn the inherited isolation off")
	}
	if !h.store.DataIsolated("work") {
		t.Error("the source must not lose its isolation")
	}
}

func TestCloneWithIsolateDataFromASharingProfile(t *testing.T) {
	real := fakeDataHome(t)
	write(t, filepath.Join(real, "opencode", "auth.json"), `{"token":"real"}`)

	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("clone", "backend", "backend-isolated", "--isolate-data")

	if !h.store.DataIsolated("backend-isolated") {
		t.Fatal("--isolate-data did not turn the isolation on")
	}
	// A sharing source: the credential comes from the real home.
	data, err := os.ReadFile(filepath.Join(h.store.DataPath("backend-isolated"), "opencode", "auth.json"))
	if err != nil {
		t.Fatalf("the credential was not seeded: %v", err)
	}
	if string(data) != `{"token":"real"}` {
		t.Errorf("credential = %s", data)
	}
}

func TestCloneRejectsContradictoryFlags(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	_, err := h.run("clone", "backend", "new", "--isolate-data", "--share-data")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "contradict each other") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestRemoveWarnsAboutAndDeletesTheIsolatedData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")
	data := h.store.DataPath("work")
	write(t, filepath.Join(data, "opencode", "auth.json"), "{}")

	// The confirmation has to say that the credentials go along.
	h.stdin.WriteString("n\n")
	out := h.mustRun("rm", "work")
	if !strings.Contains(out, data) || !strings.Contains(out, "credentials") {
		t.Errorf("the confirmation should list the data: %q", out)
	}
	if _, err := os.Stat(data); err != nil {
		t.Errorf("a cancelled rm deleted the data: %v", err)
	}

	h.mustRun("rm", "work", "-f")
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Error("the profile data was not deleted along with it")
	}
}

func TestLaunchSetsOpencodeProfile(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("open", "backend")
	if got := h.launcher.envValue(profile.EnvProfile); got != "backend" {
		t.Errorf("%s = %q, want backend", profile.EnvProfile, got)
	}

	// In shared mode too: whoever reads the variable knows nothing of the
	// sandbox.
	h.mustRun("open", "--shared", "backend")
	if got := h.launcher.envValue(profile.EnvProfile); got != "backend" {
		t.Errorf("%s in shared mode = %q", profile.EnvProfile, got)
	}
}

// Data isolation is orthogonal to HOME isolation: whoever marked the profile
// wants the separate account even when running with the global configuration
// added on top.
func TestSharedModeRespectsDataIsolation(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")

	h.mustRun("open", "--shared", "work")
	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("work"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, want %q", got, want)
	}
}

func TestExecUsesTheProfileData(t *testing.T) {
	fakeDataHome(t)
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")

	t.Setenv(launch.EnvBin, "/bin/echo")
	h.mustRun("exec", "work", "--", "/bin/echo", "hi")

	if got, want := h.launcher.envValue("XDG_DATA_HOME"), h.store.DataPath("work"); got != want {
		t.Errorf("XDG_DATA_HOME = %q, want %q", got, want)
	}
	if got := h.launcher.envValue(profile.EnvProfile); got != "work" {
		t.Errorf("%s = %q", profile.EnvProfile, got)
	}
}
