package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// decode parses a command's JSON output, failing with the raw output when it is
// not JSON — the likeliest mistake being text leaking in alongside it.
func decode[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("the output is not JSON (%v):\n%s", err, out)
	}
	return v
}

func TestListJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")
	h.mustRun("new", "frontend")
	h.mustRun("open", "frontend")

	got := decode[struct {
		Root     string `json:"root"`
		Current  string `json:"current"`
		Profiles []struct {
			Name    string `json:"name"`
			Current bool   `json:"current"`
			Strict  bool   `json:"strict"`
		} `json:"profiles"`
	}](t, h.mustRun("list", "--json"))

	if got.Current != "frontend" {
		t.Errorf("current = %q, want frontend", got.Current)
	}
	if len(got.Profiles) != 2 {
		t.Fatalf("profiles = %+v, want 2", got.Profiles)
	}
	for _, p := range got.Profiles {
		switch p.Name {
		case "backend":
			if !p.Strict || p.Current {
				t.Errorf("backend = %+v, want strict and not current", p)
			}
		case "frontend":
			if p.Strict || !p.Current {
				t.Errorf("frontend = %+v, want current and not strict", p)
			}
		default:
			t.Errorf("unexpected profile %q", p.Name)
		}
	}
}

func TestListJSONEmptyIsNotNull(t *testing.T) {
	h := newHarness(t)
	out := h.mustRun("list", "--json")
	if strings.Contains(out, "null") {
		t.Errorf("list --json with no profiles = %q, want [] instead of null", out)
	}
}

func TestShowJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--isolate-data")

	got := decode[struct {
		Name   string         `json:"name"`
		Dir    string         `json:"dir"`
		Strict bool           `json:"strict"`
		Counts map[string]int `json:"counts"`
		Data   struct {
			Isolated bool   `json:"isolated"`
			Dir      string `json:"dir"`
		} `json:"data"`
		Agent string `json:"default_agent"`
	}](t, h.mustRun("show", "backend", "--json"))

	if got.Name != "backend" || got.Dir != h.store.Path("backend") {
		t.Errorf("show = %+v", got)
	}
	if !got.Data.Isolated || got.Data.Dir != h.store.DataPath("backend") {
		t.Errorf("data = %+v, want isolated", got.Data)
	}
	if got.Agent != "backend" {
		t.Errorf("default_agent = %q", got.Agent)
	}
	if got.Counts["agent"] != 1 {
		t.Errorf("counts = %v, want 1 agent", got.Counts)
	}
}

func TestKindListJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publishes the application\n---\n")

	got := decode[[]struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Path        string `json:"path"`
	}](t, h.mustRun("skills", "backend", "--json"))

	if len(got) != 1 {
		t.Fatalf("skills = %+v, want 1", got)
	}
	if got[0].Name != "deploy" || got[0].Description != "Publishes the application" {
		t.Errorf("skill = %+v", got[0])
	}
}

func TestKindListJSONEmptyIsAList(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("skills", "backend", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("empty skills --json = %q, want []", out)
	}
}

func TestDoctorJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out, _ := h.run("doctor", "--json")
	got := decode[struct {
		Checks []struct {
			Section string   `json:"section"`
			Level   string   `json:"level"`
			Message string   `json:"message"`
			Details []string `json:"details"`
		} `json:"checks"`
		Warnings int `json:"warnings"`
		Errors   int `json:"errors"`
	}](t, out)

	if len(got.Checks) == 0 {
		t.Fatal("doctor --json returned no checks")
	}
	var hasProfiles bool
	for _, c := range got.Checks {
		if c.Section == "profiles" && strings.Contains(c.Message, "backend") {
			hasProfiles = true
		}
		if c.Level != "ok" && c.Level != "warn" && c.Level != "error" {
			t.Errorf("unexpected level %q", c.Level)
		}
	}
	if !hasProfiles {
		t.Errorf("checks = %+v, want a line for the backend profile", got.Checks)
	}
}

func TestDoctorJSONPropagatesTheExitCode(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	// An invalid opencode.json: that is an error, and errors fail.
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{ this is not json")

	out, err := h.run("doctor", "--json")
	if err == nil {
		t.Fatalf("want an error with a broken profile\n%s", out)
	}
	// Even when failing, the output is still valid JSON.
	decode[map[string]any](t, out)
}
