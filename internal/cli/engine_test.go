package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// A V2 binary with no marker must be treated as V2. Missing that, the profile
// attaches to the machine-wide V2 server and sees the global config — the leak
// this guards against.
func TestLaunchAutoDetectsV2FromTheBinary(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv(launch.EnvBin, writeExecutableVersion(t, "2.0.27"))

	h.mustRun("open", "backend")

	if got := h.launcher.envValue("XDG_STATE_HOME"); got != h.store.StatePath("backend") {
		t.Errorf("XDG_STATE_HOME = %q, want the private state %q", got, h.store.StatePath("backend"))
	}
	data, err := os.ReadFile(filepath.Join(h.store.Path("backend"), profile.ServiceFile))
	if err != nil {
		t.Fatalf("the V2 profile should get a %s: %v", profile.ServiceFile, err)
	}
	if !strings.Contains(string(data), `"port"`) {
		t.Errorf("%s = %s, want a private port", profile.ServiceFile, data)
	}
}

func TestLaunchKeepsV1WhenTheBinaryIsV1(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv(launch.EnvBin, writeExecutableVersion(t, "1.18.10"))

	h.mustRun("open", "backend")

	if got := h.launcher.envValue("XDG_STATE_HOME"); got == h.store.StatePath("backend") {
		t.Error("a V1 binary should not get private V2 state")
	}
	if _, err := os.Stat(filepath.Join(h.store.Path("backend"), profile.ServiceFile)); !os.IsNotExist(err) {
		t.Error("a V1 profile should not get a service file")
	}
}

func TestShowReportsTheEngineFromTheBinary(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	t.Setenv(launch.EnvBin, writeExecutableVersion(t, "2.0.27"))

	out := h.mustRun("show", "backend")
	if !strings.Contains(out, "engine") || !strings.Contains(out, "v2") {
		t.Errorf("show = %q, want the engine detected as v2", out)
	}
}

func writeExecutableVersion(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode")
	writeExecutable(t, path, "#!/bin/sh\nprintf 'opencode "+version+"\\n'\n")
	return path
}
