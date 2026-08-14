package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// decode interpreta a saída JSON de um comando, falhando com a saída bruta
// quando ela não for JSON — o erro mais provável é texto vazando junto.
func decode[T any](t *testing.T, out string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("saída não é JSON (%v):\n%s", err, out)
	}
	return v
}

func TestListJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend", "--strict")
	h.mustRun("new", "frontend")
	h.mustRun("frontend")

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
		t.Errorf("current = %q, quer frontend", got.Current)
	}
	if len(got.Profiles) != 2 {
		t.Fatalf("perfis = %+v, quer 2", got.Profiles)
	}
	for _, p := range got.Profiles {
		switch p.Name {
		case "backend":
			if !p.Strict || p.Current {
				t.Errorf("backend = %+v, quer estrito e não atual", p)
			}
		case "frontend":
			if p.Strict || !p.Current {
				t.Errorf("frontend = %+v, quer atual e não estrito", p)
			}
		default:
			t.Errorf("perfil inesperado %q", p.Name)
		}
	}
}

func TestListJSONVazioNaoEhNull(t *testing.T) {
	h := newHarness(t)
	out := h.mustRun("list", "--json")
	if strings.Contains(out, "null") {
		t.Errorf("list --json sem perfis = %q, quer [] em vez de null", out)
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
		t.Errorf("data = %+v, quer isolado", got.Data)
	}
	if got.Agent != "backend" {
		t.Errorf("default_agent = %q", got.Agent)
	}
	if got.Counts["agent"] != 1 {
		t.Errorf("counts = %v, quer 1 agente", got.Counts)
	}
}

func TestKindListJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	write(t, filepath.Join(h.store.Path("backend"), profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publica a aplicação\n---\n")

	got := decode[[]struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Path        string `json:"path"`
	}](t, h.mustRun("skills", "backend", "--json"))

	if len(got) != 1 {
		t.Fatalf("skills = %+v, quer 1", got)
	}
	if got[0].Name != "deploy" || got[0].Description != "Publica a aplicação" {
		t.Errorf("skill = %+v", got[0])
	}
}

func TestKindListJSONVazioEhLista(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("skills", "backend", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("skills --json vazio = %q, quer []", out)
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
		t.Fatal("doctor --json não trouxe checagens")
	}
	var temPerfis bool
	for _, c := range got.Checks {
		if c.Section == "perfis" && strings.Contains(c.Message, "backend") {
			temPerfis = true
		}
		if c.Level != "ok" && c.Level != "aviso" && c.Level != "erro" {
			t.Errorf("nível inesperado %q", c.Level)
		}
	}
	if !temPerfis {
		t.Errorf("checks = %+v, quer uma linha do perfil backend", got.Checks)
	}
}

func TestDoctorJSONPropagaOCodigoDeSaida(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	// opencode.json inválido: é erro, e erro reprova.
	write(t, filepath.Join(h.store.Path("backend"), profile.ConfigFile), "{ isto não é json")

	out, err := h.run("doctor", "--json")
	if err == nil {
		t.Fatalf("quer erro com um perfil quebrado\n%s", out)
	}
	// Mesmo reprovando, a saída continua sendo JSON válido.
	decode[map[string]any](t, out)
}
