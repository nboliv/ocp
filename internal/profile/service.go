package profile

// The V2 background service is per machine, not per process.
//
// OpenCode V2 loads agents, skills and plugins in a background server, and the
// client only talks to it. The server's port comes from <config>/service.json,
// where the default for the "latest" channel is fixed at 49374. Without a port
// of its own, every profile tries to bind that same port: the second one fails
// with "port already in use", and a client that finds the machine-wide server
// already running attaches to it and sees the global configuration — exactly
// the leak the shadow HOME is supposed to close.
//
// Giving each profile a port in its own service.json is what lets it run its
// own server under the shadow HOME.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ServiceFile is the V2 background-service configuration inside the profile.
// OpenCode reads it as <config>/service.json.
const ServiceFile = "service.json"

// EnsureServicePort writes port into the profile's service.json, preserving
// every other key. When the port is already the wanted value nothing is
// written. The profile must exist.
func (s *Store) EnsureServicePort(name string, port int) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ServiceFile)

	cfg := map[string]any{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return err
	}
	if current, ok := cfg["port"].(float64); ok && int(current) == port {
		return nil
	}
	cfg["port"] = port
	if data, err = json.MarshalIndent(cfg, "", "  "); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), filePerm)
}
