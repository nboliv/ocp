package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveRenamesAgentAndDefaultAgent(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	dir, err := s.Move("backend", "api")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(dir) != "api" {
		t.Errorf("dir = %q, want it to end in api", dir)
	}
	if s.Exists("backend") {
		t.Error("the old profile still exists")
	}

	agent := readFile(t, filepath.Join(dir, AgentDir, "api.md"))
	if !strings.Contains(agent, "name: api") {
		t.Errorf("frontmatter = %q, want name: api", agent)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentDir, "backend.md")); err == nil {
		t.Error("the old agent was not renamed")
	}

	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["default_agent"] != "api" {
		t.Errorf("default_agent = %v, want api", cfg["default_agent"])
	}
}

func TestMoveCarriesTheIsolatedData(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "personal")
	if err := s.SetDataIsolated("personal", true); err != nil {
		t.Fatal(err)
	}
	// A real credential: that is what must not be left behind.
	writeFile(t, filepath.Join(s.DataPath("personal"), "opencode", "auth.json"), `{"a":1}`)

	if _, err := s.Move("personal", "private"); err != nil {
		t.Fatal(err)
	}
	if !s.DataIsolated("private") {
		t.Error("the renamed profile lost its data isolation")
	}
	if got := CredentialsPresent(s.DataPath("private")); len(got) != 1 {
		t.Errorf("credentials in private = %v, want auth.json", got)
	}
	if _, err := os.Stat(s.DataPath("personal")); err == nil {
		t.Error("the old data was left behind and became an orphan holding a credential")
	}
}

func TestMoveUpdatesTheCurrentProfile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetCurrent("backend"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Move("backend", "api"); err != nil {
		t.Fatal(err)
	}
	current, err := s.Current()
	if err != nil {
		t.Fatal(err)
	}
	if current != "api" {
		t.Errorf("current = %q, want api", current)
	}
}

func TestMoveDiscardsTheShadowHome(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	shadow := s.HomePath("backend")
	if err := os.MkdirAll(shadow, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Move("backend", "api"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shadow); err == nil {
		t.Error("the old shadow HOME was left over; it is rebuilt on launch and must not become an orphan")
	}
}

func TestMoveRejectsExistingDestination(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	mustCreate(t, s, "frontend")

	if _, err := s.Move("backend", "frontend"); err == nil {
		t.Fatal("want an error when renaming over an existing profile")
	}
	// And nothing may have been touched.
	if !s.Exists("backend") || !s.Exists("frontend") {
		t.Error("the profiles were changed despite the error")
	}
}

func TestMoveToTheSameNameDoesNothing(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if _, err := s.Move("backend", "backend"); err != nil {
		t.Fatalf("renaming to the same name should be harmless: %v", err)
	}
	if !s.Exists("backend") {
		t.Error("the profile vanished")
	}
}

func TestMoveRejectsMissingSource(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Move("ghost", "api"); err == nil {
		t.Error("want an error when renaming a profile that does not exist")
	}
}
