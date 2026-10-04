package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStrictTogglesOnAndOff(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if s.Strict("backend") {
		t.Fatal("a new profile should not be born strict")
	}
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}
	if !s.Strict("backend") {
		t.Error("Strict = false after turning it on")
	}
	if err := s.SetStrict("backend", false); err != nil {
		t.Fatal(err)
	}
	if s.Strict("backend") {
		t.Error("Strict = true after turning it off")
	}
	// Turning it off twice is not an error.
	if err := s.SetStrict("backend", false); err != nil {
		t.Errorf("turning it off again: %v", err)
	}
}

func TestStrictTravelsWithTheClone(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Clone("backend", "backend-v2"); err != nil {
		t.Fatal(err)
	}
	if !s.Strict("backend-v2") {
		t.Error("the clone did not inherit strict mode; it is a file inside the profile")
	}
}

func TestStrictDoesNotShowUpInListings(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	if err := s.SetStrict("backend", true); err != nil {
		t.Fatal(err)
	}

	// The marker starts with a dot precisely so it does not become a profile
	// item.
	for _, k := range AllKinds {
		entries, err := List(dir, k)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if filepath.Base(e.Path) == StrictMarker {
				t.Errorf("%s showed up in the %s listing", StrictMarker, k)
			}
		}
	}
}

func TestBinReadsAndWrites(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if got := s.Bin("backend"); got != "" {
		t.Errorf("Bin = %q, want empty on a new profile", got)
	}
	if err := s.SetBin("backend", "/opt/opencode-dev"); err != nil {
		t.Fatal(err)
	}
	if got := s.Bin("backend"); got != "/opt/opencode-dev" {
		t.Errorf("Bin = %q, want /opt/opencode-dev", got)
	}
	if err := s.SetBin("backend", ""); err != nil {
		t.Fatal(err)
	}
	if got := s.Bin("backend"); got != "" {
		t.Errorf("Bin = %q after unpinning", got)
	}
}

func TestBinIgnoresCommentAfterTheFirstLine(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, BinMarker), "/opt/oc\n# test build\n")

	if got := s.Bin("backend"); got != "/opt/oc" {
		t.Errorf("Bin = %q, want only the first line", got)
	}
}

func TestBinOfMissingProfileIsEmpty(t *testing.T) {
	s := newTestStore(t)
	if got := s.Bin("ghost"); got != "" {
		t.Errorf("Bin = %q, want empty", got)
	}
}

func TestEngineDefaultsValidatesAndTravelsWithClone(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")
	if got := s.Engine("backend"); got != EngineV1 {
		t.Fatalf("Engine = %q, want default %q", got, EngineV1)
	}
	if err := s.SetEngine("backend", EngineV2); err != nil {
		t.Fatal(err)
	}
	if got := s.Engine("backend"); got != EngineV2 {
		t.Fatalf("Engine = %q, want %q", got, EngineV2)
	}
	if _, err := s.Clone("backend", "copy"); err != nil {
		t.Fatal(err)
	}
	if got := s.Engine("copy"); got != EngineV2 {
		t.Errorf("cloned engine = %q, want %q", got, EngineV2)
	}
	if err := s.SetEngine("copy", EngineV1); err != nil {
		t.Fatal(err)
	}
	if got := s.Engine("copy"); got != EngineV1 {
		t.Errorf("reset engine = %q, want %q", got, EngineV1)
	}
	if err := s.SetEngine("copy", "v3"); err == nil {
		t.Fatal("SetEngine accepted an unsupported engine")
	}
}

func TestEngineInvalidMarkerFallsBackToV1(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, EngineMarker), "unknown\n")
	if got := s.Engine("backend"); got != EngineV1 {
		t.Errorf("Engine = %q, want fallback %q", got, EngineV1)
	}
}

func TestListAgentSkills(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")

	if got, err := ListAgentSkills(dir); err != nil || len(got) != 0 {
		t.Fatalf("new profile: (%v, %v), want an empty list", got, err)
	}

	writeFile(t, filepath.Join(dir, AgentsSkillsDir, "review", SkillFile), "---\nname: review\n---\n")
	// A directory without a SKILL.md does not count: the installer would not
	// produce one.
	if err := os.MkdirAll(filepath.Join(dir, AgentsSkillsDir, "junk"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := ListAgentSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "review" {
		t.Errorf("ListAgentSkills = %v, want [review]", got)
	}
}
