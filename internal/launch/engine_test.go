package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/xdg"
)

// fakeBinary writes a shell script that answers "opencode --version" with the
// given version, so the tests do not depend on a real opencode being installed.
func fakeBinary(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode")
	script := "#!/bin/sh\nprintf 'opencode " + version + "\\n'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEngineFollowsTheBinaryWithoutAMarker(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	if _, err := store.Create("backend"); err != nil {
		t.Fatal(err)
	}

	if got := EngineFor(store, "backend", fakeBinary(t, "2.0.27")); got != profile.EngineV2 {
		t.Errorf("engine without a marker = %q, want v2", got)
	}
	if got := EngineFor(store, "backend", fakeBinary(t, "1.18.10")); got != profile.EngineV1 {
		t.Errorf("engine without a marker = %q, want v1", got)
	}
}

func TestEnginePinWinsOverTheBinary(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	if _, err := store.Create("backend"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetEngine("backend", profile.EngineV1); err != nil {
		t.Fatal(err)
	}
	if got := EngineFor(store, "backend", fakeBinary(t, "2.0.27")); got != profile.EngineV1 {
		t.Errorf("pinned engine = %q, want the pin to win", got)
	}
}

func TestEnvironIsolatesAV2BinaryWithoutAPin(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	dir, err := store.Create("backend")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBin, fakeBinary(t, "2.0.27"))
	home := t.TempDir()

	env, err := Environ(store, "backend", dir, home, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := xdg.Lookup(env, xdg.StateHome); got != store.StatePath("backend") {
		t.Errorf("XDG_STATE_HOME = %q, want the private state %q", got, store.StatePath("backend"))
	}
	if !storeHasServicePort(t, dir) {
		t.Error("a V2 profile should get a private service port")
	}
}

func TestEnvironLeavesV1Alone(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	dir, err := store.Create("backend")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBin, fakeBinary(t, "1.18.10"))
	home := t.TempDir()

	env, err := Environ(store, "backend", dir, home, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := xdg.Lookup(env, xdg.StateHome); got == store.StatePath("backend") {
		t.Errorf("a V1 profile should not get private state (got %q)", got)
	}
	if storeHasServicePort(t, dir) {
		t.Error("a V1 profile should not get a service port")
	}
}

// An inherited OPENCODE_CONFIG_DIR would add a global configuration directory
// to a profile that is supposed to see only its own. The isolated launch must
// remove it, not merely avoid setting it.
func TestEnvironDropsTheInheritedConfigDir(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	dir, err := store.Create("backend")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBin, fakeBinary(t, "1.18.10"))
	t.Setenv(profile.EnvConfigDir, "/inherited/opencode")

	env, err := Environ(store, "backend", dir, t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Lookup cannot tell "absent" from "defined but empty", and both mean the
	// inherited variable survived.
	for _, kv := range env {
		if strings.HasPrefix(kv, profile.EnvConfigDir+"=") {
			t.Errorf("env still carries %q", kv)
		}
	}
}

// Shared mode is the only mode that sets OPENCODE_CONFIG_DIR: the profile is a
// layer on the global configuration, and an inherited value must not win.
func TestEnvironSharedModeOverridesTheInheritedConfigDir(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	dir, err := store.Create("backend")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBin, fakeBinary(t, "1.18.10"))
	t.Setenv(profile.EnvConfigDir, "/inherited/opencode")

	env, err := Environ(store, "backend", dir, t.TempDir(), Options{Shared: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := xdg.Lookup(env, profile.EnvConfigDir); got != dir {
		t.Errorf("%s = %q, want the profile %q", profile.EnvConfigDir, got, dir)
	}
	var found int
	for _, kv := range env {
		if strings.HasPrefix(kv, profile.EnvConfigDir+"=") {
			found++
		}
	}
	if found != 1 {
		t.Errorf("%s appears %d times, want exactly 1", profile.EnvConfigDir, found)
	}
}

func TestEnvironDropsInheritedStrictVars(t *testing.T) {
	store := profile.NewStore(t.TempDir())
	dir, err := store.Create("backend")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range profile.StrictEnv {
		t.Setenv(v.Key, "1")
	}

	t.Setenv(EnvBin, fakeBinary(t, "1.18.10"))
	env, err := Environ(store, "backend", dir, t.TempDir(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range profile.StrictEnv {
		for _, kv := range env {
			if strings.HasPrefix(kv, v.Key+"=") {
				t.Errorf("non-strict env still carries %q", kv)
			}
		}
	}

	t.Setenv(EnvBin, fakeBinary(t, "2.0.27"))
	v2Env, err := Environ(store, "backend", dir, t.TempDir(), Options{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := xdg.Lookup(v2Env, "OPENCODE_DISABLE_PROJECT_CONFIG"); got != "1" {
		t.Errorf("OPENCODE_DISABLE_PROJECT_CONFIG = %q, want 1", got)
	}
	for _, kv := range v2Env {
		if strings.HasPrefix(kv, "OPENCODE_DISABLE_EXTERNAL_SKILLS=") {
			t.Errorf("strict V2 env still carries %q", kv)
		}
	}
}

func storeHasServicePort(t *testing.T, dir string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, profile.ServiceFile))
	if err != nil {
		return false
	}
	return len(data) > 0
}
