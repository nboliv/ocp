package profile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureServicePortCreatesTheFile(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "backend")

	if err := s.EnsureServicePort("backend", 20001); err != nil {
		t.Fatal(err)
	}
	cfg := readJSONMap(t, filepath.Join(s.Path("backend"), ServiceFile))
	if cfg["port"] != float64(20001) {
		t.Errorf("port = %v, want 20001", cfg["port"])
	}
}

func TestEnsureServicePortKeepsTheOtherKeys(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	writeFile(t, filepath.Join(dir, ServiceFile), `{"password":"secret","port":1}`)

	if err := s.EnsureServicePort("backend", 20002); err != nil {
		t.Fatal(err)
	}
	cfg := readJSONMap(t, filepath.Join(dir, ServiceFile))
	if cfg["port"] != float64(20002) {
		t.Errorf("port = %v, want 20002", cfg["port"])
	}
	if cfg["password"] != "secret" {
		t.Errorf("password = %v, want it preserved", cfg["password"])
	}
}

func TestEnsureServicePortIsIdempotent(t *testing.T) {
	s := newTestStore(t)
	dir := mustCreate(t, s, "backend")
	path := filepath.Join(dir, ServiceFile)

	if err := s.EnsureServicePort("backend", 20003); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureServicePort("backend", 20003); err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !first.ModTime().Equal(second.ModTime()) {
		t.Error("EnsureServicePort rewrote the file with the same port")
	}
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg
}
