package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileSharesDataByDefault(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if s.DataIsolated("backend") {
		t.Error("a new profile should not isolate data")
	}
	if _, err := os.Stat(s.DataPath("backend")); !os.IsNotExist(err) {
		t.Error("a sharing profile should have no data directory")
	}
}

func TestSetDataIsolated(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatalf("turn on: %v", err)
	}
	if !s.DataIsolated("backend") {
		t.Error("DataIsolated = false after turning it on")
	}
	if info, err := os.Stat(s.DataPath("backend")); err != nil || !info.IsDir() {
		t.Errorf("the data directory was not created: %v", err)
	}
	// The marker explains itself: whoever runs into it in the profile
	// understands.
	if got := readFile(t, filepath.Join(dir, DataMarker)); !strings.Contains(got, s.DataPath("backend")) {
		t.Errorf("marker = %q, should mention the data directory", got)
	}

	// Turning it off preserves the data: turning it back on has to find it
	// again.
	writeFile(t, filepath.Join(s.DataPath("backend"), "opencode", "auth.json"), "{}")
	if err := s.SetDataIsolated("backend", false); err != nil {
		t.Fatalf("turn off: %v", err)
	}
	if s.DataIsolated("backend") {
		t.Error("DataIsolated = true after turning it off")
	}
	if _, err := os.Stat(filepath.Join(s.DataPath("backend"), "opencode", "auth.json")); err != nil {
		t.Errorf("turning isolation off must not delete the data: %v", err)
	}
}

func TestSetDataIsolatedIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	for i := 0; i < 2; i++ {
		if err := s.SetDataIsolated("backend", true); err != nil {
			t.Fatalf("turn on %d: %v", i, err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := s.SetDataIsolated("backend", false); err != nil {
			t.Fatalf("turn off %d: %v", i, err)
		}
	}
}

func TestSetDataIsolatedOnMissingProfile(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetDataIsolated("nope", true); err == nil {
		t.Fatal("expected an error")
	}
	if s.DataIsolated("nope") || s.DataIsolated("../escape") {
		t.Error("DataIsolated should be false for an invalid or missing profile")
	}
}

// The marker travels with the copy: cloning an isolated profile gives an
// isolated profile.
func TestCloneInheritsDataIsolation(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Clone("backend", "backend-v2"); err != nil {
		t.Fatal(err)
	}
	if !s.DataIsolated("backend-v2") {
		t.Error("the clone should inherit data isolation")
	}
	// But not the data itself: each profile has its own directory.
	if s.DataPath("backend-v2") == s.DataPath("backend") {
		t.Error("both profiles point at the same data directory")
	}
}

func TestDeleteRemovesIsolatedData(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(s.DataPath("backend"), "opencode", "auth.json"), "{}")

	if _, err := s.Delete("backend"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.DataPath("backend")); !os.IsNotExist(err) {
		t.Error("the profile data should have been deleted along with it")
	}
}

func TestSeedCredentials(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	// OpenCode's auth.json is 0600 and has to stay that way.
	authSrc := filepath.Join(src, "opencode", "auth.json")
	writeFile(t, authSrc, `{"token":"x"}`)
	if err := os.Chmod(authSrc, 0o600); err != nil {
		t.Fatal(err)
	}
	// account.json does not exist at the source: absence is not an error.

	copied, err := SeedCredentials(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(copied, ",") != "auth.json" {
		t.Errorf("copied = %v, want [auth.json]", copied)
	}

	authDst := filepath.Join(dst, "opencode", "auth.json")
	if got := readFile(t, authDst); got != `{"token":"x"}` {
		t.Errorf("content = %q", got)
	}
	info, err := os.Stat(authDst)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("permission = %o, want 600", perm)
	}
}

func TestSeedCredentialsDoesNotOverwrite(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	writeFile(t, filepath.Join(src, "opencode", "auth.json"), "source")
	writeFile(t, filepath.Join(dst, "opencode", "auth.json"), "destination")

	copied, err := SeedCredentials(dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 0 {
		t.Errorf("copied = %v, an existing credential must not be overwritten", copied)
	}
	if got := readFile(t, filepath.Join(dst, "opencode", "auth.json")); got != "destination" {
		t.Errorf("destination credential = %q, it was overwritten", got)
	}
}

func TestSeedCredentialsIgnoresSourceEqualToDestination(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "opencode", "auth.json"), "x")

	copied, err := SeedCredentials(dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(copied) != 0 {
		t.Errorf("copied = %v, want none", copied)
	}
}

func TestCredentialsPresent(t *testing.T) {
	dir := t.TempDir()
	if got := CredentialsPresent(dir); len(got) != 0 {
		t.Errorf("empty directory = %v", got)
	}
	writeFile(t, filepath.Join(dir, "opencode", "account.json"), "{}")
	writeFile(t, filepath.Join(dir, "opencode", "auth.json"), "{}")

	// The order follows CredentialFiles, not the disk's.
	if got := strings.Join(CredentialsPresent(dir), ","); got != "auth.json,account.json" {
		t.Errorf("CredentialsPresent = %q", got)
	}
}

func TestDefaultDataHomeRespectsXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/data/mine")
	got, err := DefaultDataHome()
	if err != nil {
		t.Fatal(err)
	}
	if got != "/data/mine" {
		t.Errorf("DefaultDataHome = %q", got)
	}

	t.Setenv("XDG_DATA_HOME", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home")
	}
	got, err = DefaultDataHome()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); got != want {
		t.Errorf("DefaultDataHome = %q, want %q", got, want)
	}
}

func TestOrphans(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetDataIsolated("backend", true); err != nil {
		t.Fatal(err)
	}

	if orphans, err := s.Orphans(); err != nil || len(orphans) != 0 {
		t.Fatalf("Orphans = %v, %v — nothing has been deleted yet", orphans, err)
	}

	// An "rm -rf" on the profile, outside ocp, leaves both behind.
	writeFile(t, filepath.Join(s.HomePath("backend"), ".config", "marker"), "x")
	if err := os.RemoveAll(s.Path("backend")); err != nil {
		t.Fatal(err)
	}

	orphans, err := s.Orphans()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{s.DataPath("backend"), s.HomePath("backend")}
	if strings.Join(orphans, ",") != strings.Join(want, ",") {
		t.Errorf("Orphans = %v, want %v", orphans, want)
	}
}
